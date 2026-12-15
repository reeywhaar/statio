import { useQuery } from "@tanstack/react-query";

import { getProjectsById, getProjectsByIdTypes } from "@app/api/actions";
import { qk } from "@app/api/keys";
import { Link } from "@app/islands/app/Link";
import { defaultView, paths, type View } from "@app/islands/app/route";

export function useProject(id: string) {
  return useQuery({
    queryKey: qk.project(id),
    queryFn: () => getProjectsById(id),
  });
}

export function useTypes(id: string) {
  return useQuery({
    queryKey: qk.types(id),
    queryFn: () => getProjectsByIdTypes(id),
  });
}

const tab =
  "inline-flex min-h-8 items-center rounded-md px-2.5 text-sm whitespace-nowrap text-muted hover:bg-fill hover:text-fg aria-[current=page]:bg-fill aria-[current=page]:text-fg";

/**
 * A project's name and its three pages. The dashboard and Live carry the view between them, so
 * going to Live and back keeps the filters; Live reads all of it but the period.
 */
export function ProjectNav({
  id,
  at,
  view = defaultView,
}: {
  id: string;
  at: "dashboard" | "live" | "project";
  view?: View;
}) {
  const project = useProject(id);
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <h1 className="min-w-0 truncate text-xl font-semibold">
        {project.data?.project.name ?? (project.isError ? "Project" : " ")}
      </h1>
      <nav className="flex gap-0.5" aria-label="Project">
        <Link
          href={paths.dashboard(id, view)}
          aria-current={at === "dashboard" ? "page" : undefined}
          className={tab}
        >
          Dashboard
        </Link>
        <Link
          href={paths.live(id, view)}
          aria-current={at === "live" ? "page" : undefined}
          className={tab}
        >
          Live
        </Link>
        <Link
          href={paths.project(id)}
          aria-current={at === "project" ? "page" : undefined}
          className={tab}
        >
          Settings
        </Link>
      </nav>
    </div>
  );
}
