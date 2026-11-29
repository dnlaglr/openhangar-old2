import { useMutation } from "@connectrpc/connect-query";
import { projectNameFromUrl } from "@openhangar/client";
import { ProjectService } from "@openhangar/protocol/v1/client";
import { MergeMode, type Project } from "@openhangar/protocol/v1/model";
import { type FormEvent, useState } from "react";
import { Dialog } from "../../../shared/components/Dialog";
import { errorMessage, invalidate } from "../../../shared/lib/rpc";

type Props = { open: boolean; onClose: () => void; onAdded: (project: Project) => void };

export function AddProjectDialog({ open, onClose, onAdded }: Props) {
  return (
    <Dialog open={open} onClose={onClose} title="Add project">
      <AddProjectForm onCancel={onClose} onAdded={onAdded} />
    </Dialog>
  );
}

const mergeModes = [
  { value: MergeMode.PR, label: "Pull request", hint: "Finished work opens a PR on the remote." },
  { value: MergeMode.LOCAL, label: "Local merge", hint: "Finished work merges into the default branch locally." },
];

function AddProjectForm({ onCancel, onAdded }: { onCancel: () => void; onAdded: Props["onAdded"] }) {
  const [remoteUrl, setRemoteUrl] = useState("");
  const [name, setName] = useState("");
  const [defaultBranch, setDefaultBranch] = useState("");
  const [mergeMode, setMergeMode] = useState(MergeMode.PR);
  const add = useMutation(ProjectService.method.addProject, {
    onSuccess: async ({ project }) => {
      await invalidate(ProjectService.method.listProjects);
      if (project) onAdded(project);
    },
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const url = remoteUrl.trim();
    add.mutate({
      remoteUrl: url,
      name: name.trim() || projectNameFromUrl(url),
      defaultBranch: defaultBranch.trim(),
      mergeMode,
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <label className="flex flex-col gap-1">
        <span>Repository URL</span>
        <input
          required
          // biome-ignore lint/a11y/noAutofocus: the URL is the only required field in a dialog the user just opened.
          autoFocus
          className="field font-mono text-xs"
          value={remoteUrl}
          onChange={(e) => setRemoteUrl(e.target.value)}
          placeholder="git@github.com:owner/repo.git"
        />
      </label>
      <div className="grid grid-cols-2 gap-3">
        <label className="flex flex-col gap-1">
          <span>Name</span>
          <input
            className="field"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={projectNameFromUrl(remoteUrl) || "owner/repo"}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span>Default branch</span>
          <input
            className="field font-mono text-xs"
            value={defaultBranch}
            onChange={(e) => setDefaultBranch(e.target.value)}
            placeholder="Remote default"
          />
        </label>
      </div>
      <fieldset className="flex flex-col gap-1.5">
        <legend className="mb-1">When work is finished</legend>
        {mergeModes.map((mode) => (
          <label key={mode.value} className="flex items-start gap-2">
            <input
              type="radio"
              name="merge-mode"
              className="mt-1 accent-accent"
              checked={mergeMode === mode.value}
              onChange={() => setMergeMode(mode.value)}
            />
            <span>
              {mode.label}
              <span className="block text-xs text-muted">{mode.hint}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {add.error && (
        <p role="alert" className="wrap-anywhere text-danger">
          {errorMessage(add.error)}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <button type="button" className="btn btn-ghost" onClick={onCancel}>
          Cancel
        </button>
        <button type="submit" className="btn btn-primary" disabled={add.isPending}>
          {add.isPending ? "Cloning…" : "Add project"}
        </button>
      </div>
    </form>
  );
}
