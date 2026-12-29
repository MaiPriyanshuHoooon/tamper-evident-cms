// The few outline icons the screens need, drawn here so that nothing is fetched.

const PATHS = {
  search: "M10 3a7 7 0 1 0 0 14a7 7 0 1 0 0-14zM21 21l-6-6",
  dashboard: "M4 4h6v8H4zM4 16h6v4H4zM14 12h6v8h-6zM14 4h6v4h-6z",
  newCase: "M11 19H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h4l3 3h7a2 2 0 0 1 2 2v3M15 18h6M18 15v6",
  folders: "M9 4h3l2 2h5a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM17 17v1a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2h2",
  package: "M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9",
  certificate: "M5 8V5a2 2 0 0 1 2-2h7l5 5v11a2 2 0 0 1-2 2h-5M14 3v5h5M4 14a3 3 0 1 0 6 0 3 3 0 1 0-6 0M5 16.5V22l2-1.5L9 22v-5.5",
  timeline: "M4 16l6-7 5 5 5-6M3 16a1 1 0 1 0 2 0 1 1 0 1 0-2 0M9 9a1 1 0 1 0 2 0 1 1 0 1 0-2 0M14 14a1 1 0 1 0 2 0 1 1 0 1 0-2 0M19 8a1 1 0 1 0 2 0 1 1 0 1 0-2 0",
  inbox: "M4 4h16v16H4zM4 13h4l2 3h4l2-3h4",
  flag: "M5 21V5c4-3 9 3 14 0v9c-5 3-10-3-14 0",
  checklist: "M10 21H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v7M8 8h5M8 12h3M14 19l2 2 5-5",
  users: "M5 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M3 21v-2a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v2M16 3.1a4 4 0 0 1 0 7.8M21 21v-2a4 4 0 0 0-3-3.8",
  userCheck: "M6 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M5 21v-2a4 4 0 0 1 4-4h3M15 18l2 2 4-4",
  userPlus: "M6 7a4 4 0 1 0 8 0 4 4 0 1 0-8 0M5 21v-2a4 4 0 0 1 4-4h3M16 18h6M19 15v6",
  microscope: "M5 21h14M6 18h4M8 18v-3M9 15a6 6 0 0 0 4-10M10 3l4 2-3 7-4-2zM13 21a7 7 0 0 0 6-7",
  report: "M14 3v5h5M19 9v10a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h7l5 5M9 17l1-3 4-4 2 2-4 4z",
  id: "M5 3h14v18H5zM10 9a2 2 0 1 0 4 0 2 2 0 1 0-4 0M8 17c1-4 7-4 8 0",
  server: "M4 4h16v7H4zM4 13h16v7H4zM7 7.5h.01M7 16.5h.01",
  database: "M4 6c0-4 16-4 16 0s-16 4-16 0v12c0 3 6 3.5 9 3M4 12c0 3 6 3.5 9 3M16 19h6M19 16l3 3-3 3",
  history: "M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5M12 7v5l3 2",
  shield: "M12 3l8 3v5c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6zM10.5 11a1.5 1.5 0 1 0 3 0 1.5 1.5 0 1 0-3 0M12 12.5V15",
  help: "M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M9.5 9.5a2.5 2.5 0 1 1 3.500 2.300c-.7.3-1 .8-1 1.700M12 17h.01",
  bell: "M6 9a6 6 0 0 1 12 0c0 6 2 8 2 8H4s2-2 2-8M9.5 20a2.6 2.6 0 0 0 5 0",
  check: "M5 12l5 5L20 7",
  progress: "M12 3a9 9 0 0 1 4 1M19 7a9 9 0 0 1 2 4M21 14a9 9 0 0 1-2 4M16 20a9 9 0 0 1-4 1M8 20a9 9 0 0 1-3-2M3.5 14a9 9 0 0 1 0-4M5 6a9 9 0 0 1 3-2",
  clock: "M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M12 7v5l3 3",
  eye: "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12M9 12a3 3 0 1 0 6 0 3 3 0 1 0-6 0",
  ban: "M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M5.7 5.7l12.6 12.6",
  warning: "M12 4L2 20h20zM12 10v4M12 17h.01",
  pause: "M6 5h3.5v14H6zM14.5 5H18v14h-3.5z",
  usb: "M12 21v-17M9 6l3-3 3 3M10 19a2 2 0 1 0 4 0 2 2 0 1 0-4 0M7 9v3c0 2 5 3 5 4M17 8v4c0 2-5 3-5 4M6 7h2v2H6zM16 6h2v2h-2z",
  filter: "M4 5h16l-6.200 7.300V19l-3.600-1.800v-4.900z",
  leave: "M10 4H5v16h5M15 8l4 4-4 4M19 12H9",
  lock: "M5 11h14v10H5zM8 11V7a4 4 0 0 1 8 0v4M12 15v2",
  info: "M3 12a9 9 0 1 0 18 0 9 9 0 1 0-18 0M12 11v6M12 7.5h.01",
  file: "M14 3v5h5M19 9v10a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h7l5 5M9 13h6M9 17h6",
  image: "M4 4h16v16H4zM4 16l5-5 6 6M14 14l2-2 4 4M15 8h.01",
  close: "M6 6l12 12M18 6L6 18",
  back: "M15 5l-7 7 7 7",
  forward: "M9 5l7 7-7 7",
  settings: "M4 7h9M17 7h3M4 17h3M11 17h9M13 7a2 2 0 1 0 4 0 2 2 0 1 0-4 0M7 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0",
  plus: "M12 5v14M5 12h14",
  upload: "M12 16V4M7 9l5-5 5 5M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2",
  mobile: "M7 3h10v18H7zM11 18h2",
  laptop: "M5 6h14v10H5zM2 19h20",
  card: "M7 3h10v18H5V8zM10 7v3M13 7v3",
  cctv: "M4 4h16v4H4zM6 8a6 6 0 0 0 12 0M10 11a2 2 0 1 0 4 0 2 2 0 1 0-4 0M5 21h14",
  drone: "M9 9h6v6H9zM9 9L6 6M15 9l3-3M9 15l-3 3M15 15l3 3M3 6a3 3 0 1 0 3-3M21 6a3 3 0 1 0-3-3M3 18a3 3 0 1 0 3 3M21 18a3 3 0 1 0-3 3",
  chip: "M6 6h12v12H6zM10 10h4v4h-4zM9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3",
  files: "M15 3v4h4M15 3H9a1 1 0 0 0-1 1v12a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1V7zM16 17v3a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1h2",
  cloud: "M7 18a4.5 4.5 0 0 1-.5-9 6 6 0 0 1 11.5 2 3.5 3.5 0 0 1-.5 7z",
  link: "M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1",
  sun: "M8 12a4 4 0 1 0 8 0 4 4 0 1 0-8 0M12 2.500v2M12 19.500v2M4.500 4.500l1.500 1.500M18 18l1.500 1.500M2.500 12h2M19.500 12h2M4.500 19.500L6 18M18 6l1.500-1.500",
  moon: "M20 14.500A8.500 8.500 0 1 1 9.500 4a6.700 6.700 0 0 0 10.500 10.500z",
  eyeOff: "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12M9 12a3 3 0 1 0 6 0 3 3 0 1 0-6 0M4 4l16 16",
} as const;

export type IconName = keyof typeof PATHS;

export function Icon({ name, size = 18, className }: { name: IconName; size?: number; className?: string }) {
  return (
    <svg
      className={className ? `icon ${className}` : "icon"}
      data-icon={name}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d={PATHS[name]} pathLength={1} />
    </svg>
  );
}
