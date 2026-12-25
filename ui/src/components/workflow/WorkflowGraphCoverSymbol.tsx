import { type ReactNode } from "react";

const outline = "#182638";

function Face({ d, fill }: { d: string; fill: string }) {
  return <path d={d} fill={fill} stroke={outline} strokeWidth={1.4} strokeLinejoin="round" />;
}

function Shadow({ width = 26, y = 21 }: { width?: number; y?: number }) {
  return <ellipse cx={4} cy={y} rx={width} ry={8} fill="#24364c" opacity={0.23} />;
}

function Start({ scheduled }: { scheduled: boolean }) {
  return (
    <>
      <Shadow />
      <circle cx={3} cy={3} r={23} fill="#557795" stroke={outline} strokeWidth={1.8} />
      <circle cy={-2} r={23} fill="#dceaf7" stroke={outline} strokeWidth={1.8} />
      {scheduled ? (
        <path d="M0-17V-2l10 6M0 14v3M-19-2h2M17-2h2" stroke="#294963" strokeWidth={2.6} fill="none" strokeLinecap="round" />
      ) : (
        <Face d="M-7-14 14-2-7 10Z" fill="#435e82" />
      )}
    </>
  );
}

function End() {
  return (
    <>
      <Shadow y={13} />
      <Face d="M-25-4 0-19 25-4V8L0 23-25 8Z" fill="#a9bed2" />
      <Face d="M-25-4 0-19 25-4 0 11Z" fill="#e4edf7" />
      <Face d="M0 11 25-4V8L0 23Z" fill="#7390ad" />
    </>
  );
}

function Fork({ color }: { color: string }) {
  return <path d="M-39-6-8-24Q0-29 8-24L39-6Q49 0 39 6L8 24Q0 29-8 24L-39 6Q-49 0-39-6Z" fill={color} stroke={outline} strokeOpacity={0.14} />;
}

function Certificate() {
  return (
    <>
      <Shadow />
      <Face d="M-19-30 7-16 19-1V29L-19 8Z" fill="#abc7df" />
      <Face d="M-19-30 4-17V-6L16 1V24L-19 5Z" fill="#e3edf7" />
      <Face d="M4-17 16 1 4-6Z" fill="#8faec7" />
      <path d="M-13-17-1-10M-13-10 6 1M-13-3 5 7" stroke="#385a77" strokeWidth={1.8} />
      <Face d="M9 13 5 26 11 24 15 29 18 15Z" fill="#ca7513" />
      <circle cx={14} cy={12} r={8} fill="#ffd255" stroke="#7e4a19" strokeWidth={1.4} />
    </>
  );
}

function Folder() {
  return (
    <>
      <Shadow width={30} />
      <Face d="M-28-14-12-23-4-19 12-28 32-17V6L4 24-28 4Z" fill="#bf8d3a" />
      <Face d="M-22-20-3-31 21-17 20 7 2 16-22 3Z" fill="#e5eff8" />
      <path d="M-16-17-1-8M-13-12 0-5" stroke="#627f96" strokeWidth={1.8} />
      <Face d="M-28-7 4 10 32-7 27 12 4 26-24 10Z" fill="#f8d27c" />
      <Face d="M4 10 32-7 27 12 4 26Z" fill="#d5a042" />
    </>
  );
}

function Rack({ local = false }: { local?: boolean }) {
  return (
    <>
      <Shadow width={30} y={17} />
      {[6, -5, -16].map((y) => (
        <g key={y} transform={`translate(0 ${y})`}>
          <Face d="M-24-2 0-16 24-2V7L0 21-24 7Z" fill="#9db6cf" />
          <Face d="M-24-2 0-16 24-2 0 12Z" fill="#e7f1fb" />
          <Face d="M0 12 24-2V7L0 21Z" fill="#6585a5" />
          <path d="M-19 3-16 5M-13 7-10 9" stroke="#243e58" strokeWidth={1.4} />
        </g>
      ))}
      {local && (
        <g transform="translate(24 17)">
          <circle r={12} fill="#d2f1e4" stroke="#327060" strokeWidth={1.6} />
          <path
            d="M-6-3A6.7 6.7 0 0 1 6-2M6 2A6.7 6.7 0 0 1-6 2M3-2H6V-6M-3 2H-6V6"
            fill="none"
            stroke="#28634f"
            strokeWidth={1.7}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>
      )}
    </>
  );
}

function Terminal() {
  return (
    <>
      <Shadow width={23} />
      <Face d="M-24-20 14 0V22L-24 2Z" fill="#55748c" />
      <Face d="M-20-15 10 1V16L-20 0Z" fill="#263f56" />
      <Face d="M-24 2 14 22 27 15-11-5Z" fill="#a6bfd4" />
      <Face d="M-24-20-18-24 20-4 14 0Z" fill="#b6cde1" />
      <Face d="M14 0 20-4V18L14 22Z" fill="#7999b4" />
      <path d="M-16-10-9-3-15-1M-6 3 1 7" stroke="#e6f9f4" strokeWidth={1.7} fill="none" strokeLinecap="round" />
    </>
  );
}

function RemoteRack() {
  return (
    <>
      <path d="M-26 8 25-7" stroke="#375c8a" strokeWidth={2.4} strokeDasharray="4 3" />
      <g transform="translate(-30 9) scale(.86)">
        <Terminal />
      </g>
      <g transform="translate(29 -7) scale(.88)">
        <Rack />
      </g>
      <g transform="translate(3 1)">
        <circle r={9} fill="#dce8ff" stroke="#32598d" strokeWidth={1.4} />
        <path d="M-2.5-1V-3a2.5 2.5 0 0 1 5 0v2" fill="none" stroke="#32598d" strokeWidth={1.4} />
        <rect x={-4} y={-1} width={8} height={6} rx={1} fill="#32598d" />
      </g>
    </>
  );
}

function DeployTray() {
  return (
    <>
      <Shadow width={33} />
      <Face d="M-29-1 0-18 29-1V12L0 29-29 12Z" fill="#629a9d" />
      <Face d="M-29-1 0-18 29-1 0 16Z" fill="#c2e5e4" />
      <Face d="M-20-1 0-12 20-1 0 10Z" fill="#326773" />
      <Face d="M-29-1 0 16V29L-29 12Z" fill="#83baba" />
      <Face d="M-6-34H6v13h8L0-7-14-21h8Z" fill="#50a99f" />
    </>
  );
}

function Envelope({ alert }: { alert?: "invalid" | "failure" }) {
  return (
    <>
      <Shadow width={21} y={18} />
      <Face d="M-19-20 19 2V24L-19 2Z" fill="#ffca3b" />
      <Face d="M-19-20 19 2 0 8Z" fill="#ffe58c" />
      <path d="M-18 1-5-7M18 22 5 8" stroke="#886100" strokeWidth={1.3} fill="none" />
      {alert && (
        <g transform="translate(17 17)">
          <circle r={8.5} fill="#ffeaeb" stroke="#941e25" strokeWidth={1.4} />
          <path d={alert === "invalid" ? "M-3-3 3 3M-3 3 3-3" : "M0-4V1M0 4v.3"} fill="none" stroke="#941e25" strokeWidth={1.9} strokeLinecap="round" />
        </g>
      )}
    </>
  );
}

function Monitor() {
  return (
    <>
      <Shadow width={29} />
      <Face d="M-26-26-20-30 27-3 21 1V21L15 25-26 1Z" fill="#6384a3" />
      <Face d="M-26-26 21 1V22L-26-5Z" fill="#bfd3e7" />
      <Face d="M-22-20 17 3V15L-22-7Z" fill="#3d6885" />
      <Face d="M-10 5-10 13 4 21 11 17 3 13V12Z" fill="#a6bdd1" />
      <path d="M-16-11-10-7-6-9-2 1 3-1 10 5" fill="none" stroke="#e2f8ff" strokeWidth={1.6} strokeLinecap="round" />
    </>
  );
}

function Hourglass() {
  return (
    <>
      <Shadow width={22} y={17} />
      <Face d="M-17-23 16-23 9-4 2 0 9 5 16 22H-17L-10 5-3 0-10-4Z" fill="#dbe7f1" />
      <Face d="M-19-26 0-33 20-26V-20H-19ZM-19 21H20V26L0 32-19 26Z" fill="#7894b1" />
      <path d="M-10-15h20L0-3ZM-1 7l10 13H-10Z" fill="#e2aa36" />
    </>
  );
}

const symbols = {
  manual: <Start scheduled={false} />,
  scheduled: <Start scheduled />,
  end: <End />,
  delay: <Hourglass />,
  condition: <Fork color="#0065c8" />,
  handler: <Fork color="#ff9a00" />,
  apply: <Certificate />,
  upload: <Folder />,
  monitor: <Monitor />,
  deploy: <DeployTray />,
  local: <Rack local />,
  ssh: <RemoteRack />,
} satisfies Record<string, ReactNode>;

export type WorkflowGraphCoverSymbolName = keyof typeof symbols | "notify";

const WorkflowGraphCoverSymbol = ({ symbol, alert }: { symbol: WorkflowGraphCoverSymbolName; alert?: "invalid" | "failure" }) =>
  symbol === "notify" ? <Envelope alert={alert} /> : symbols[symbol];

export default WorkflowGraphCoverSymbol;
