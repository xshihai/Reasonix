import { plural } from "../i18n";

/** How many tabs a conversation's workbench holds, counted by its kernel. An
 *  absent number is a kernel that does not report one, not an empty workbench. */
export function WorkbenchCount({ n }: { n?: number }) {
  if (!n || n <= 0) return null;
  const label = plural(n, "session.n_1_workbench_tab", "session.n_workbench_tabs");
  return (
    <i className="wbcount" role="img" aria-label={label} title={label}>
      {n > 9 ? "9+" : n}
    </i>
  );
}
