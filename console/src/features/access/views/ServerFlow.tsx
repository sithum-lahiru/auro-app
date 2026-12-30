import { Button } from "@astryxdesign/core/Button";
import { Card } from "@astryxdesign/core/Card";
import { CheckboxList, CheckboxListItem } from "@astryxdesign/core/CheckboxList";
import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Fragment, useState } from "react";
import { HelpBelow } from "../../../shared/components/astryx/HelpBelow";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type {
  AccessItem,
  ServerDraft,
  SignIn,
  Tool,
} from "../../../shared/services/access/access-types";
import type { Refusal } from "../../../shared/utils/refusal";
import { DataKindList } from "./DataKindList";

export type ServerFlowProps = {
  /** The server to edit, or none to add one. */
  server?: AccessItem;
  people: string[];
  countries: string[];
  dataKinds: string[];
  /** Made-up details that would be accepted, for the demo. */
  dummy: ServerDraft;
  /** The demo's ways for a connection to fail. */
  problems: { value: string; label: string }[];
  /** The tools the server offers, once it's connected. */
  found?: { name: string; about?: string }[];
  /** Who would lose which tools if only these were kept. */
  lostBy: (tools: Tool[]) => { agent: string; tools: string }[];
  isBusy: boolean;
  error?: Refusal;
  /** Connecting has only just failed, so its button says so for a moment. */
  hasJustFailed: boolean;
  onConnect: (draft: ServerDraft, problem: string | undefined) => void;
  onBack: () => void;
  onSave: (draft: ServerDraft, tools: Tool[], keyReplaced: boolean) => void;
  onClose: () => void;
};

const signIns: SignIn[] = ["API key", "None"];
const works = "works";
// Fits each word the button says, so it's the same size from step to step.
const buttonWidth = "min-w-20";

// What can be added. Nothing is chosen at first.
const Adding = { nothing: "", server: "server" } as const;
type Adding = (typeof Adding)[keyof typeof Adding];
const addable = [
  { value: Adding.nothing, label: "Choose one" },
  { value: Adding.server, label: "MCP server" },
];

/**
 * Adds an MCP server, or edits one: first its connection, then its tools. Adding
 * starts by asking what to add, and the form follows once that's chosen.
 */
export function ServerFlow(props: ServerFlowProps) {
  const { server, found } = props;
  const connection = server?.connection;
  const [adding, setAdding] = useState<Adding>(Adding.nothing);
  const [draft, setDraft] = useState<ServerDraft>({
    name: server?.name ?? "",
    url: connection?.url ?? "",
    signIn: connection?.signIn ?? "API key",
    headerName: connection?.headerName || "Authorization",
    owner: server?.owner ?? "",
    country: connection?.country ?? "",
  });
  // Kept apart from the draft, so it never reaches the page's data.
  const [key, setKey] = useState("");
  const [problem, setProblem] = useState(works);
  // The kinds of data for each tool that's ticked, none at first.
  const [picked, setPicked] = useState<Record<string, string[]>>(
    Object.fromEntries((connection?.tools ?? []).map((tool) => [tool.name, tool.data])),
  );

  const set = (change: Partial<ServerDraft>) => setDraft({ ...draft, ...change });
  const hasSavedKey = connection?.signIn === "API key";
  const isReady =
    draft.name.trim() &&
    draft.url.trim() &&
    draft.owner &&
    draft.country &&
    (draft.signIn === "None" || (draft.headerName.trim() && (key || hasSavedKey)));

  if (found) {
    const tools = found.flatMap(({ name }): Tool[] => {
      const data = picked[name];
      if (data === undefined) return [];
      const before = connection?.tools.find((tool) => tool.name === name);
      return [{ ...before, name, data }];
    });
    const lost = server ? props.lostBy(tools) : [];
    return (
      <PanelLayout
        title="Choose tools"
        notices={[
          {
            status: "success",
            title: `Connected. ${found.length} ${found.length === 1 ? "tool" : "tools"} found.`,
          },
        ]}
        caution={
          lost.length > 0
            ? {
                title: `${lost.length} ${lost.length === 1 ? "agent" : "agents"} will lose a tool`,
                description: lost.map((one) => `${one.agent}: ${one.tools}`).join(". "),
              }
            : undefined
        }
        onClose={props.onClose}
        onBack={props.onBack}
        isBackDisabled={props.isBusy}
        error={props.error}
        footer={
          <Button
            label={server ? "Save" : "Finish"}
            variant="primary"
            className={buttonWidth}
            isDisabled={tools.length === 0 || tools.some((tool) => tool.data.length === 0)}
            isLoading={props.isBusy}
            onClick={() => props.onSave(draft, tools, key !== "")}
          />
        }
      >
        <Text as="p" color="secondary">
          Tick the tools agents may be given, and the kinds of data each one touches.
        </Text>
        {/* Out by a row's own 8px of padding, so the checkboxes start where the text does. */}
        <div className="-mx-2">
          <CheckboxList
            label="Tools"
            isLabelHidden
            value={Object.keys(picked)}
            onChange={(names) =>
              setPicked(Object.fromEntries(names.map((name) => [name, picked[name] ?? []])))
            }
          >
            {found.map((tool) => {
              const data = picked[tool.name];
              return (
                <Fragment key={tool.name}>
                  <CheckboxListItem value={tool.name} label={tool.name} description={tool.about} />
                  {data ? (
                    <li className="pt-1 pr-2 pb-3 pl-10">
                      <DataKindList
                        tool={tool.name}
                        kinds={props.dataKinds}
                        value={data}
                        onChange={(kinds) => setPicked({ ...picked, [tool.name]: kinds })}
                      />
                    </li>
                  ) : null}
                </Fragment>
              );
            })}
          </CheckboxList>
        </div>
      </PanelLayout>
    );
  }

  const hasForm = server !== undefined || adding === Adding.server;
  return (
    <PanelLayout
      title={server ? `Edit ${server.name}` : "Add Connector"}
      onClose={props.onClose}
      error={hasForm ? props.error : undefined}
      footer={
        hasForm ? (
          <Button
            label={props.hasJustFailed ? "Failed" : "Connect"}
            variant={props.hasJustFailed ? "destructive" : "primary"}
            className={buttonWidth}
            isDisabled={!isReady || props.hasJustFailed}
            isLoading={props.isBusy}
            onClick={() => props.onConnect(draft, problem === works ? undefined : problem)}
          />
        ) : undefined
      }
    >
      {server ? null : (
        <Selector
          label="What do you want to add?"
          options={addable}
          value={adding}
          onChange={(value) => setAdding(value === Adding.server ? Adding.server : Adding.nothing)}
        />
      )}
      {hasForm ? (
        <>
          {server ? null : (
            <TextInput
              label="Name"
              placeholder="Policy documents"
              value={draft.name}
              onChange={(name) => set({ name })}
            />
          )}
          <HelpBelow help="Whoever runs the server can tell you.">
            {(helpId) => (
              <TextInput
                label="Server address"
                aria-describedby={helpId}
                type="url"
                placeholder="https://"
                value={draft.url}
                onChange={(url) => set({ url })}
              />
            )}
          </HelpBelow>
          <Selector
            label="Sign-in"
            options={signIns}
            value={draft.signIn}
            onChange={(value) => set({ signIn: value === "None" ? "None" : "API key" })}
          />
          {draft.signIn === "API key" ? (
            <>
              <TextInput
                label="Header name"
                value={draft.headerName}
                onChange={(headerName) => set({ headerName })}
              />
              <HelpBelow help="This demo doesn't send or keep it. Don't type a real one.">
                {(helpId) => (
                  <TextInput
                    label="API key"
                    aria-describedby={helpId}
                    type="password"
                    autoComplete="off"
                    placeholder={hasSavedKey ? "Saved. Type a new one to replace it" : undefined}
                    value={key}
                    onChange={setKey}
                  />
                )}
              </HelpBelow>
            </>
          ) : null}
          {server ? null : (
            <Selector
              label="Owner"
              placeholder="Choose a person"
              options={props.people}
              value={draft.owner || undefined}
              onChange={(owner) => set({ owner: owner ?? "" })}
            />
          )}
          <Selector
            label="Where its data is kept"
            placeholder="Choose a country"
            options={props.countries}
            value={draft.country || undefined}
            onChange={(country) => set({ country: country ?? "" })}
          />
          <Card variant="muted">
            <div className="flex flex-col items-start gap-4">
              <div className="w-full">
                <HelpBelow help="Nothing is really called.">
                  {(helpId) => (
                    <Selector
                      label="Demo only: what should happen?"
                      aria-describedby={helpId}
                      options={[{ value: works, label: "It works" }, ...props.problems]}
                      value={problem}
                      onChange={(value) => setProblem(value ?? works)}
                    />
                  )}
                </HelpBelow>
              </div>
              {server ? null : (
                <Button
                  label="Fill dummy data"
                  variant="secondary"
                  onClick={() => {
                    setDraft(props.dummy);
                    setKey("not-a-real-key");
                  }}
                />
              )}
            </div>
          </Card>
        </>
      ) : null}
    </PanelLayout>
  );
}
