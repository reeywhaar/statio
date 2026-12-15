import type { SVGProps } from "react";

/**
 * Icons are 2px outlined, sized to the text beside them, and silent: the sentence already says
 * it.
 */
export function Icon({ children, ...props }: SVGProps<SVGSVGElement>) {
  return (
    <svg
      viewBox="0 0 24 24"
      width="1em"
      height="1em"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      {...props}
    >
      {children}
    </svg>
  );
}

export const CheckIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M4 12.5 9 17.5 20 6.5" />
  </Icon>
);

export const QuestionIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="12" cy="12" r="9.5" />
    <path d="M9.4 9.2a2.8 2.8 0 1 1 3.4 3.2c-.6.2-1 .7-1 1.3v.5" />
    <path d="M11.8 17.3h.01" />
  </Icon>
);

export const CrossIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M6 6l12 12M18 6L6 18" />
  </Icon>
);

export const CopyIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <rect x="9" y="9" width="11" height="11" rx="2" />
    <path d="M5 15V6a1 1 0 0 1 1-1h9" />
  </Icon>
);

export const DotsIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="5.5" cy="12" r="1" />
    <circle cx="12" cy="12" r="1" />
    <circle cx="18.5" cy="12" r="1" />
  </Icon>
);

export const ChevronDownIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M6 9.5 12 15.5 18 9.5" />
  </Icon>
);

/** Opens somewhere else, in another tab: a box with an arrow leaving it. */
export const ExternalIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M14 4h6v6M20 4l-9 9" />
    <path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />
  </Icon>
);

/**
 * Six teeth rather than eight: at 14px with a 2px stroke, eight close the gaps between them and
 * the outline reads as a blurred ring.
 */
export const CogIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M9.68 4.87 10 1.69a10.5 10.5 0 0 1 4 0l.32 3.18a7.5 7.5 0 0 1 2.7 1.56l2.9-1.32a10.5 10.5 0 0 1 2.01 3.47l-2.59 1.86a7.5 7.5 0 0 1 0 3.12l2.59 1.86a10.5 10.5 0 0 1-2.01 3.47l-2.9-1.32a7.5 7.5 0 0 1-2.7 1.56L14 22.31a10.5 10.5 0 0 1-4 0l-.32-3.18a7.5 7.5 0 0 1-2.7-1.56l-2.9 1.32a10.5 10.5 0 0 1-2.01-3.47l2.59-1.86a7.5 7.5 0 0 1 0-3.12L2.07 8.58a10.5 10.5 0 0 1 2.01-3.47l2.9 1.32a7.5 7.5 0 0 1 2.7-1.56Z" />
    <circle cx="12" cy="12" r="3" />
  </Icon>
);

export const KeyIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="8" cy="15" r="4" />
    <path d="m10.8 12.2 8.7-8.7M16 7l2.5 2.5M19 4l2 2" />
  </Icon>
);

/** Light: the light scheme. */
export const SunIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="12" cy="12" r="4" />
    <path d="M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4" />
  </Icon>
);

/** Dark: the dark scheme. */
export const MoonIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
  </Icon>
);

/**
 * Yin and yang: light and dark both, as the system says, for the scheme. The dots are what make
 * it read as one rather than as a half-filled circle; at 14px they still show.
 */
export const YinYangIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="12" cy="12" r="9" />
    <path
      d="M12 3a9 9 0 0 1 0 18a4.5 4.5 0 0 1 0-9a4.5 4.5 0 0 0 0-9ZM13.6 16.5a1.6 1.6 0 1 0-3.2 0a1.6 1.6 0 1 0 3.2 0Z"
      fill="currentColor"
      fillRule="evenodd"
      stroke="none"
    />
    <circle cx="12" cy="7.5" r="1.6" fill="currentColor" stroke="none" />
  </Icon>
);

export const SearchIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <circle cx="11" cy="11" r="6.5" />
    <path d="m16 16 4.5 4.5" />
  </Icon>
);

/** A handle to drag by: two columns of dots. */
export const GripIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p} fill="currentColor" stroke="none">
    <circle cx="9" cy="6" r="1.6" />
    <circle cx="15" cy="6" r="1.6" />
    <circle cx="9" cy="12" r="1.6" />
    <circle cx="15" cy="12" r="1.6" />
    <circle cx="9" cy="18" r="1.6" />
    <circle cx="15" cy="18" r="1.6" />
  </Icon>
);

/** Again, from the server: an arrow coming round on itself. */
export const RefreshIcon = (p: SVGProps<SVGSVGElement>) => (
  <Icon {...p}>
    <path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3" />
    <path d="M19.5 4.5v4h-4" />
  </Icon>
);
