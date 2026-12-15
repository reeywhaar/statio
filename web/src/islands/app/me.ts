import { useQuery } from "@tanstack/react-query";

import { getAuthMe } from "@app/api/actions";
import { qk } from "@app/api/keys";

/** Who is signed in, asked once a page: it changes only by signing in again. */
export function useMe() {
  return useQuery({ queryKey: qk.me, queryFn: getAuthMe, staleTime: Infinity });
}
