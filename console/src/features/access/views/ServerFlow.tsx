import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { Card } from "@astryxdesign/core/Card";
import { CheckboxInput } from "@astryxdesign/core/CheckboxInput";
import { Icon } from "@astryxdesign/core/Icon";
import { Selector } from "@astryxdesign/core/Selector";
import { Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { useState } from "react";
import { PlusIcon } from "../../../shared/components/astryx/icons";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type {
  AccessItem,
  ServerDraft,
  SignIn,
  Tool,
} from "../../../shared/services/access/access-types";

export type ServerFlowProps = {
  /** The server to edit, or none to add one. */
  server?: AccessItem;
  people: string[];
  countries: string[];
  dataKinds: string[];
  /** The demo's ways for a connection to fail. */
  problems: { value: string; label: string }[];
  /** The tools the server offers, once it's connected. */
  found?: { name: string; about?: string }[];
  /** Who would lose which tools if only these were kept. */
  lostBy: (tools: Tool[]) => { agent: string; tools: string }[];
  isBusy: boolean;
  error?: string;
  onConnect: (draft: ServerDraft, problem: string | undefined) => void;
  onBack: () => void;
  onSave: (draft: ServerDraft, tools: Tool[], keyReplaced: boolean) => void;
  onClose: () => void;
};

const signIns: SignIn[] = ["API key", "None"];
const works = "works";

/** Adds an MCP server, or edits one: first its connection, then its tools. */
export function ServerFlow(props: ServerFlowProps) {
  const { server, found } = props;
  const connection = server?.connection;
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
  // The kind of data for each tool that's ticked. "" is ticked with none chosen.
  const [picked, setPicked] = useState<Record<string, string>>(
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
        onClose={props.onClose}
        onBack={props.isBusy ? undefined : props.onBack}
        error={props.error}
        footer={
          <Button
            label={server ? "Save" : "Add"}
            icon={server ? undefined : <Icon icon={PlusIcon} size="xsm" />}
            variant="primary"
            isDisabled={tools.length === 0 || tools.some((tool) => !tool.data)}
            isLoading={props.isBusy}
            onClick={() => props.onSave(draft, tools, key !== "")}
          />
        }
      >
        <Banner
          status="success"
          title={`Connected. ${found.length} ${found.length === 1 ? "tool" : "tools"} found.`}
        />
        <Text as="p" color="secondary">
          Tick the tools agents may be given, and say what kind of data each one touches.
        </Text>
        <ul className="flex flex-col divide-y divide-line">
          {found.map((tool) => {
            const data = picked[tool.name];
            return (
              <li key={tool.name} className="flex min-h-14 items-center justify-between gap-3 py-2">
                <CheckboxInput
                  label={tool.name}
                  description={tool.about}
                  value={data !== undefined}
                  onChange={(isPicked) => {
                    const { [tool.name]: _, ...rest } = picked;
                    setPicked(isPicked ? { ...rest, [tool.name]: "" } : rest);
                  }}
                />
                {data === undefined ? null : (
                  <div className="shrink-0">
                    <Selector
                      label={`Data in ${tool.name}`}
                      isLabelHidden
                      placeholder="Kind of data"
                      width={170}
                      options={props.dataKinds}
                      value={data || undefined}
                      onChange={(kind) => {
                        if (kind) setPicked({ ...picked, [tool.name]: kind });
                      }}
                    />
                  </div>
                )}
              </li>
            );
          })}
        </ul>
        {lost.length > 0 ? (
          <div role="status">
            <Banner
              status="warning"
              title={`${lost.length} ${lost.length === 1 ? "agent" : "agents"} will lose a tool`}
              description={lost.map((one) => `${one.agent}: ${one.tools}`).join(". ")}
            />
          </div>
        ) : null}
      </PanelLayout>
    );
  }

  return (
    <PanelLayout
      title={server ? `Edit ${server.name}` : "Add an MCP server"}
      onClose={props.onClose}
      error={props.error}
      footer={
        <Button
          label="Connect"
          variant="primary"
          isDisabled={!isReady}
          isLoading={props.isBusy}
          onClick={() => props.onConnect(draft, problem === works ? undefined : problem)}
        />
      }
    >
      {server ? null : (
        <TextInput
          label="Name"
          placeholder="Policy documents"
          value={draft.name}
          onChange={(name) => set({ name })}
        />
      )}
      <TextInput
        label="Server address"
        description="Whoever runs the server can tell you."
        type="url"
        placeholder="https://"
        value={draft.url}
        onChange={(url) => set({ url })}
      />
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
          <TextInput
            label="API key"
            description="This demo doesn't send or keep it. Don't type a real one."
            type="password"
            autoComplete="off"
            placeholder={hasSavedKey ? "Saved. Type a new one to replace it" : undefined}
            value={key}
            onChange={setKey}
          />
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
        <Selector
          label="Demo only: what should happen?"
          description="Nothing is really called."
          options={[{ value: works, label: "It works" }, ...props.problems]}
          value={problem}
          onChange={(value) => setProblem(value ?? works)}
        />
      </Card>
    </PanelLayout>
  );
}
