export function Landscape({ className = "" }: { className?: string }) {
  return (
    <svg
      className={className}
      viewBox="0 0 740 340"
      fill="none"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="sky" x2="0" y2="340" gradientUnits="userSpaceOnUse">
          <stop stopColor="#477464" />
          <stop offset="1" stopColor="#95ae78" />
        </linearGradient>
        <linearGradient
          id="field"
          x1="100"
          y1="150"
          x2="400"
          y2="380"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#9eae69" />
          <stop offset="1" stopColor="#537856" />
        </linearGradient>
      </defs>
      <path fill="url(#sky)" d="M0 0h740v340H0z" />
      <circle cx="573" cy="76" r="32" fill="#e7d49c" />
      <path
        d="M0 181 96 103l61 42 88-96 120 118 83-82 112 95 82-63 98 61v162H0z"
        fill="#466e58"
      />
      <path
        d="m98 101 59 44 88-96 38 37-26-10-14 15-16-5-57 72z"
        fill="#799276"
        opacity=".7"
      />
      <path
        d="M0 224c114-52 173-88 276-64 100 23 123 57 221 30 92-26 179-22 243 7v143H0z"
        fill="#65845c"
      />
      <path
        d="M0 279c122-92 256-92 390-22s253 9 350-26v109H0z"
        fill="url(#field)"
      />
      <path d="M740 224c-133-8-203 31-274 116h274z" fill="#c0bd80" />
      <path
        d="M740 246c-109-13-178 21-239 94M740 275c-94-21-157 9-199 65M740 306c-69-24-111-8-144 34"
        stroke="#7d9565"
        strokeWidth="3"
      />
      <path
        d="M0 259c140-79 252-65 369-13M0 286c141-82 257-64 383-6M0 313c139-78 269-54 393-4M96 228l29 112m62-126 30 126m62-112 33 112"
        stroke="#c1c68d"
        strokeWidth="2"
        opacity=".55"
      />
      <path
        d="M395 340c-6-40-65-62-43-89 26-30 133-17 164-47"
        stroke="#d9cb9a"
        strokeWidth="13"
      />
      <path
        d="M395 340c-6-40-65-62-43-89 26-30 133-17 164-47"
        stroke="#e1d5af"
        strokeWidth="8"
      />
      <g>
        <path d="M469 194h53v38h-53z" fill="#dec99b" />
        <path d="m461 195 34-29 35 29z" fill="#a87350" />
        <path d="m495 166 35 29h-10l-25-21-25 21h-9z" fill="#d39a65" />
        <path d="M488 209h12v23h-12z" fill="#5c6150" />
        <path d="M507 204h8v10h-8zm-30 0h7v10h-7z" fill="#839483" />
      </g>
      <g transform="translate(88 19) scale(.83)">
        <path d="M469 194h53v38h-53z" fill="#e4d4ac" />
        <path d="m461 195 34-29 35 29z" fill="#8c6047" />
        <path d="m495 166 35 29h-10l-25-21-25 21h-9z" fill="#c69165" />
        <path d="M488 209h12v23h-12z" fill="#5c6150" />
        <path d="M507 204h8v10h-8zm-30 0h7v10h-7z" fill="#839483" />
      </g>
      <g transform="translate(190 0) scale(.8)">
        <path d="M469 194h53v38h-53z" fill="#e4d4ac" />
        <path d="m461 195 34-29 35 29z" fill="#ad7950" />
        <path d="M488 209h12v23h-12z" fill="#5c6150" />
        <path d="M507 204h8v10h-8z" fill="#839483" />
      </g>
      {[
        { x: 445, y: 218, s: 1 },
        { x: 552, y: 207, s: 0.8 },
        { x: 626, y: 207, s: 1.2 },
        { x: 672, y: 226, s: 1.6 },
        { x: 300, y: 219, s: 0.7 },
        { x: 427, y: 196, s: 0.6 },
      ].map(({ x, y, s }, i) => (
        <g key={i} transform={`translate(${x} ${y}) scale(${s})`}>
          <path d="M0 0v-44" stroke="#455c44" strokeWidth="4" />
          <ellipse
            cy="-42"
            rx="15"
            ry="25"
            fill={i % 2 ? "#365e46" : "#3e6749"}
          />
          <path d="m0-25 6-13m-6 9-6-10" stroke="#64845b" strokeWidth="1.5" />
        </g>
      ))}
      <path
        d="m496 98 7-4 7 4m11-12 6-4 6 4"
        stroke="#c8d1ad"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
      <g fill="#dce0ab" opacity=".7">
        <circle cx="158" cy="263" r="1.5" />
        <circle cx="210" cy="281" r="1.5" />
        <circle cx="80" cy="291" r="1.5" />
        <circle cx="270" cy="307" r="1.5" />
      </g>
    </svg>
  );
}
