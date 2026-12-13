export interface JobRootProps {
  /** The job's folder root; "" for jobs of This machine. */
  path: string;
}

/**
 * Which folder a job acted on. Its result can arrive while another folder is
 * on screen, and the paths it lists are relative to this one.
 */
export default function JobRoot({ path }: JobRootProps) {
  return (
    <p className="text-xs text-neutral-500">
      {path === "" ? (
        "Every registered project"
      ) : (
        <>
          Folder <code className="break-all font-mono text-neutral-700">{path}</code>
        </>
      )}
    </p>
  );
}
