//go:build acceptance

package registryapi

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"
)

// The three agents the scenarios name, all the seed's.
const (
	keyApplicantHelper = "applicant-helper"
	keyIntakeAgent     = "intake-agent"
	keyM365Copilot     = "m365-copilot"
)

var namedAgents = []string{keyApplicantHelper, keyIntakeAgent, keyM365Copilot}

// Requirement: The agent list.
func TestTheAgentList(t *testing.T) {
	t.Run("Northwind's agents", func(t *testing.T) {
		e := newEnv(t)
		wantKeys := e.keyedAgents(t)
		jordan := e.personNamed(t, "Jordan Blake")
		maya := e.personNamed(t, "Maya Chen")

		p := e.page(t, agentsPath, e.auditor(t))
		items := decodeAgents(t, p)

		var gotKeys []string
		for _, a := range items {
			if a.Key != nil {
				gotKeys = append(gotKeys, *a.Key)
			}
		}
		if !slices.Equal(gotKeys, wantKeys) {
			t.Errorf("%s: the items with a key are %q, want the database's active agents and vendor agents with a key, in key order: %q",
				p.what, gotKeys, wantKeys)
		}
		wantKeyedFirst(t, p.what, agentsListed(items))
		for _, key := range namedAgents {
			if !slices.Contains(gotKeys, key) {
				t.Errorf("%s: no item has the key %s", p.what, key)
			}
		}

		if a, ok := agentByKey(items, keyApplicantHelper); ok {
			const what = "applicant-helper"
			if a.Type != "vendor_agent" {
				t.Errorf("%s's type is %q, want vendor_agent", what, a.Type)
			}
			if a.DisplayName == nil || *a.DisplayName != "Applicant helper" {
				t.Errorf("%s's displayName is %s, want \"Applicant helper\"", what, describe(a.DisplayName))
			}
			if a.Source != "seeded" {
				t.Errorf("%s's source is %q, want seeded", what, a.Source)
			}
			wantOwner(t, what, a.Owner, jordan, "Jordan Blake", "person")
		}
		if a, ok := agentByKey(items, keyIntakeAgent); ok {
			const what = "intake-agent"
			if a.Type != "agent" {
				t.Errorf("%s's type is %q, want agent", what, a.Type)
			}
			wantOwner(t, what, a.Owner, maya, "Maya Chen", "")
		}
		if a, ok := agentByKey(items, keyM365Copilot); ok {
			wantAbsent(t, "m365-copilot", a.has, "owner")
		}

		for _, a := range items {
			if a.Type == "person" || a.Type == "app" {
				t.Errorf("%s: %s is listed with type %s, want only agents and vendor agents", p.what, a.name(), a.Type)
			}
		}
	})

	t.Run("an agent Auro has seen that nobody declared", func(t *testing.T) {
		e := newEnv(t)
		firstSeen := time.Date(2026, time.November, 3, 9, 15, 0, 0, time.UTC)
		found := insertAgent(t, e.db, agentRow{typ: "vendor_agent", source: "observed", firstSeenAt: firstSeen})
		// client-c is created a second after client-b, but committed first and
		// with the lower id, so only created_at makes client-b the earliest.
		insertIdentity(t, e.db, identityRow{
			id: "00000000-0000-4000-8000-00000000000c", principalID: found,
			subject: "client-c", createdAt: firstSeen.Add(time.Second),
		})
		insertIdentity(t, e.db, identityRow{
			id: "ffffffff-ffff-4fff-bfff-fffffffffffb", principalID: found,
			subject: "client-b", createdAt: firstSeen,
		})

		items := e.allAgents(t, agentsPath, e.auditor(t))
		at := slices.IndexFunc(items, func(a agentItem) bool { return a.ID == found })
		if at < 0 {
			t.Fatalf("GET %s, followed to its last page, doesn't list the observed agent %s", agentsPath, found)
		}
		for _, a := range items[at+1:] {
			if a.Key != nil {
				t.Errorf("%s, which has a key, comes after the observed agent, want every item with a key before it", a.name())
			}
		}

		a := items[at]
		const what = "the observed agent"
		wantAbsent(t, what, a.has, "key")
		wantAbsent(t, what, a.has, "displayName")
		wantAbsent(t, what, a.has, "owner")
		if a.ExternalID == nil || *a.ExternalID != "client-b" {
			t.Errorf("%s's externalId is %s, want \"client-b\", the subject of its earliest identity", what, describe(a.ExternalID))
		}
		if a.Source != "observed" {
			t.Errorf("%s's source is %q, want observed", what, a.Source)
		}
		if a.FirstSeenAt == nil {
			t.Errorf("%s has no firstSeenAt, want %s", what, firstSeen.Format(time.RFC3339))
		} else if got, err := time.Parse(time.RFC3339Nano, *a.FirstSeenAt); err != nil || !got.Equal(firstSeen) {
			t.Errorf("%s's firstSeenAt is %q, want %s", what, *a.FirstSeenAt, firstSeen.Format(time.RFC3339))
		}
	})

	t.Run("retired agents stay out", func(t *testing.T) {
		e := newEnv(t)
		const retiredKey = "old-intake-agent"
		retired := insertAgent(t, e.db, agentRow{
			typ: "agent", key: retiredKey, name: "Old intake agent", source: "declared", status: "retired",
		})
		s := e.auditor(t)

		// Without a source, with the retired agent's own, and with every source.
		for _, query := range []string{"", "?source=declared", "?source=declared&source=observed&source=seeded"} {
			path := agentsPath + query
			items := e.allAgents(t, path, s)
			for _, a := range items {
				if a.ID == retired || (a.Key != nil && *a.Key == retiredKey) {
					t.Errorf("GET %s lists the retired agent %s", path, retiredKey)
				}
			}
			if query == "" {
				if _, ok := agentByKey(items, keyIntakeAgent); !ok {
					t.Errorf("GET %s doesn't list intake-agent, so its leaving out %s proves nothing", path, retiredKey)
				}
			}
		}
	})

	t.Run("filtered by source", func(t *testing.T) {
		e := newEnv(t)
		observed := insertAgent(t, e.db, agentRow{typ: "agent", source: "observed"})
		s := e.auditor(t)

		first := e.page(t, agentsPath+"?source=observed", s)
		items := decodeAgents(t, first)
		if !slices.ContainsFunc(items, func(a agentItem) bool { return a.ID == observed }) {
			t.Errorf("%s doesn't hold the observed agent %s", first.what, observed)
		}
		for _, a := range items {
			if a.Source != "observed" {
				t.Errorf("%s holds %s, whose source is %q", first.what, a.name(), a.Source)
			}
		}

		second := e.page(t, agentsPath+"?source=declared&source=seeded", s)
		items = decodeAgents(t, second)
		for _, key := range namedAgents {
			if _, ok := agentByKey(items, key); !ok {
				t.Errorf("%s doesn't hold %s", second.what, key)
			}
		}
		for _, a := range items {
			if a.Source == "observed" {
				t.Errorf("%s holds %s, whose source is observed", second.what, a.name())
			}
		}
	})

	t.Run("following the cursor across the keyless agents", func(t *testing.T) {
		e := newEnv(t)
		added := addObservedAgents(t, e.db, 120)
		s := e.auditor(t)

		unpagedPage := e.page(t, agentsPath+"?limit=200", s)
		if unpagedPage.next != "" {
			t.Fatalf("%s has a nextCursor, so the unpaged list isn't one page", unpagedPage.what)
		}
		unpaged := agentsListed(decodeAgents(t, unpagedPage))
		unpagedIDs := ids(unpaged)
		for _, id := range added {
			if !slices.Contains(unpagedIDs, id) {
				t.Fatalf("%s doesn't list the added observed agent %s", unpagedPage.what, id)
			}
		}

		const limit = 50
		path := fmt.Sprintf("%s?limit=%d", agentsPath, limit)
		var pages [][]listed
		for _, p := range e.follow(t, path, s) {
			pages = append(pages, agentsListed(decodeAgents(t, p)))
		}
		wantFollowed(t, "GET "+path+", followed", unpaged, pages, limit)
	})

	t.Run("a page that ends on the last keyed agent", func(t *testing.T) {
		e := newEnv(t)
		wantKeys := e.keyedAgents(t, "seeded")
		if len(wantKeys) == 0 {
			t.Fatal("the seed holds no active agent or vendor agent with a key")
		}
		observed := insertAgent(t, e.db, agentRow{typ: "agent", source: "observed"})
		s := e.auditor(t)

		path := fmt.Sprintf("%s?source=seeded&source=observed&limit=%d", agentsPath, len(wantKeys))
		first := e.page(t, path, s)
		firstItems := decodeAgents(t, first)
		var gotKeys []string
		for _, a := range firstItems {
			gotKeys = append(gotKeys, a.name())
		}
		if !slices.Equal(gotKeys, wantKeys) {
			t.Errorf("%s holds %q, want exactly the seeded agents with a key, in key order: %q", first.what, gotKeys, wantKeys)
		}
		if first.next == "" {
			t.Fatalf("%s has no nextCursor, want one to the observed agent", first.what)
		}

		second := e.page(t, withCursor(t, path, first.next), s)
		secondItems := decodeAgents(t, second)
		if !slices.ContainsFunc(secondItems, func(a agentItem) bool { return a.ID == observed }) {
			t.Errorf("the second page, %s, doesn't hold the observed agent %s", second.what, observed)
		}
		for _, a := range secondItems {
			if slices.ContainsFunc(firstItems, func(b agentItem) bool { return b.ID == a.ID }) {
				t.Errorf("%s is on both pages", a.name())
			}
		}
	})

	t.Run("a cursor from another list", func(t *testing.T) {
		e := newEnv(t)
		s := e.auditor(t)

		policies := e.page(t, policiesPath+"?limit=1", s)
		if policies.next == "" {
			t.Fatalf("%s has no nextCursor, so there's no policies cursor to send", policies.what)
		}
		agents := e.page(t, agentsPath+"?limit=1", s)
		if agents.next == "" {
			t.Fatalf("%s has no nextCursor, so there's no agents cursor to send", agents.what)
		}

		for _, c := range []struct{ name, path string }{
			{"the agents with a policies cursor", agentsPath + "?cursor=" + url.QueryEscape(policies.next)},
			{"the policies with an agents cursor", policiesPath + "?cursor=" + url.QueryEscape(agents.next)},
		} {
			t.Run(c.name, func(t *testing.T) {
				what := "GET " + c.path
				resp := e.get(t, c.path, &s)
				wantProblem(t, what, resp, http.StatusBadRequest, "invalid-request")
				wantNoData(t, what, resp)
			})
		}
	})
}
