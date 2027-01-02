import React, { useId } from "react";

// A coastal railway poster. The arch crops the landscape but not the postmark.
// Paint servers are local to each print (the footer is always at night).
const arch = "M22 594V310a298 298 0 0 1 596 0v284Z";

function Palm({ x, y, scale = 1, ink, light }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${scale})`} fill={ink}>
      <path d="M-9 260Q-22 136 0 0Q-10 151 8 260Z" />
      <path d="M-3 0Q-66-87-134-12Q-99-30-76-28L-83-19L-65-27Q-20-17-3 0M0 0Q-12-66-78-84Q-51-81-32-53L-38-69Q-2-42 0 0M0 0Q-21-66 37-107Q30-82 18-68L23-83Q1-56 0 0M0 0Q27-93 116-54Q76-64 61-48L74-48Q40-43 0 0" />
      <path d="M-2 0Q-68-35-99 54L-69 25L-73 38L-49 14L-51 26L-30 6ZM-1 0Q-51 7-45 89L-30 48L-28 60L-17 26ZM0 0Q42-46 118 13Q75-4 64 1L70 8L44-1L51 7Q28-1 0 0M0 0Q57-7 69 70L47 45L48 56L30 25L32 35Z" />
      <path
        fill={light}
        d="M0 0Q22-87 105-59Q50-64 0 0M0 0Q-38-75-129-17Q-44-55 0 0M0 0Q62-11 110 9Q56-24 0 0"
      />
    </g>
  );
}

function Hotel({ night }) {
  const wall = night ? "#405a78" : "#ffda99";
  const shade = night ? "#233957" : "#e57450";
  const trim = night ? "#9aa9bb" : "#fff3c9";
  const shutter = night ? "#102842" : "#18605f";
  const red = night ? "#ae504d" : "#d84e32";
  return (
    <g transform="translate(337 215)">
      <path fill={shade} d="M-58 215V92L-3 55H216V216Z" />
      <path fill={wall} d="M-57 96H227V215H-57Z" />
      <path fill={red} d="M-71 96L-44 66H201L232 96Z" />
      <path fill={trim} d="M-66 96H232V104H-66Z" />
      <path fill={shade} d="M39 43L68 16H153L181 44V218H39Z" />
      <path fill={wall} d="M67 25H178V217H67Z" />
      <path fill={red} d="M29 43L58 0H147L189 43Z" />
      <path fill={night ? "#663c55" : "#a73f31"} d="M29 43L58 0H88L66 43Z" />
      <path fill={trim} d="M29 43H189V51H29ZM-59 155H226V161H-59Z" />
      <path stroke={shutter} strokeWidth="2" d="M102 1V-45" />
      <path
        d="M32 46H186M-59 101H39M181 101H226"
        stroke={shade}
        strokeWidth="2"
      />
      <path d="M83 67H74M162 67H171" stroke={red} strokeWidth="2" />
      <path fill={red} d="M103-45Q127-55 148-36Q124-41 103-29Z" />
      <text
        x="123"
        y="71"
        textAnchor="middle"
        fill={night ? "#ffdb87" : shutter}
        fontFamily="Georgia, serif"
        fontSize="16"
        letterSpacing="3"
      >
        HÔTEL
      </text>
      {[-43, -4, 36, 80, 115, 150, 191].map((x, i) => (
        <g key={x}>
          {(i >= 3 && i < 6 ? [80, 121] : [115]).map((y) => (
            <g key={y} transform={`translate(${x} ${y})`}>
              <rect x="-7" y="1" width="29" height="27" fill={shutter} />
              <rect x="-1" width="17" height="29" fill={trim} />
              <rect
                x="1"
                y="2"
                width="13"
                height="25"
                fill={night && i !== 2 ? "#ffc466" : "#254055"}
              />
              <path
                d="M7.5 0V28M0 11H15M-3 29H18"
                stroke={trim}
                strokeWidth="1.5"
              />
            </g>
          ))}
          <path
            fill={night ? "#f5ae5d" : shutter}
            d={`M${x - 4} 217v-27a12 12 0 0 1 24 0v27Z`}
          />
        </g>
      ))}
      <path d="M-59 157H218L229 177H-71Z" fill={trim} />
      {Array.from({ length: 17 }, (_, i) => (
        <path
          key={i}
          d={`M${-59 + i * 16.5} 157h8l${i * 1.35 - 11} 20h-9Z`}
          fill={red}
        />
      ))}
      <path stroke={shade} strokeWidth="5" d="M-72 178H230" />
    </g>
  );
}

export default function Riviera({ night, className, title }) {
  const id = useId().replace(/:/g, "");
  const url = (key) => `url(#${id}-${key})`;
  const ink = night ? "#091f35" : "#10464a";
  const leaf = night ? "#22616a" : "#278075";
  const foam = night ? "#86d0d2" : "#fff6cb";
  const paper = "#fff4d8";
  const gold = night ? "#ffe69e" : "#ffab47";
  return (
    <svg
      viewBox="0 0 640 616"
      className={className}
      role="img"
      aria-label={
        title ||
        (night
          ? "Un hôtel illuminé au bord de la Méditerranée"
          : "Un voilier arrive au pied d'un hôtel de la Riviera")
      }
    >
      <defs>
        <clipPath id={`${id}-print`}>
          <path d={arch} />
        </clipPath>
        <linearGradient id={`${id}-sky`} x2="0" y2="1">
          <stop stopColor={night ? "#0e254b" : "#5fbfca"} />
          <stop offset=".58" stopColor={night ? "#455789" : "#ffe7ae"} />
          <stop offset="1" stopColor={night ? "#eb8e7a" : "#ffb27b"} />
        </linearGradient>
        <linearGradient id={`${id}-sea`} x2=".28" y2="1">
          <stop stopColor={night ? "#235582" : "#44bdb9"} />
          <stop offset="1" stopColor={night ? "#102d55" : "#087584"} />
        </linearGradient>
        <pattern
          id={`${id}-glints`}
          width="92"
          height="36"
          patternUnits="userSpaceOnUse"
        >
          <path
            d="M3 8h21M53 22h35M22 33h12"
            stroke={foam}
            strokeWidth="2"
            opacity=".45"
          />
        </pattern>
      </defs>
      <path
        d={arch}
        fill="none"
        stroke="currentColor"
        strokeWidth="1.2"
        transform="translate(-8 -8) scale(1.025)"
        opacity=".6"
      />
      <g clipPath={url("print")}>
        <path fill={url("sky")} d="M0 0H640V404H0Z" />
        <circle cx="211" cy="214" r={night ? 49 : 79} fill={gold} />
        {night ? (
          <path
            d="M192 169a49 49 0 1 0 66 58a54 54 0 0 1-66-58Z"
            fill={paper}
          />
        ) : (
          <path
            fill={paper}
            opacity=".82"
            d="M32 188L184 181L122 192H32ZM92 231L310 225L224 234ZM316 116L540 112L375 123Z"
          />
        )}
        {night &&
          Array.from({ length: 36 }, (_, i) => (
            <circle
              key={i}
              cx={(i * 173) % 612}
              cy={38 + ((i * i * 31 + 79 * i) % 215)}
              r={i % 3 === 0 ? 2 : 1}
              fill={paper}
            />
          ))}
        <path
          d="M54 256Q79 241 115 272L144 263L211 314L294 285L326 303L411 247L594 288L640 380H0Z"
          fill={night ? "#354777" : "#89b2ac"}
        />
        <path
          d="M0 263L63 267L94 288L131 292L154 319L197 336L225 367H0ZM600 224L490 303L398 280L299 327L260 328L217 368H640Z"
          fill={night ? "#24365d" : "#488b92"}
        />
        <path d="M0 311L101 336L130 355L195 374H0Z" fill={leaf} />
        {Array.from({ length: 11 }, (_, i) => (
          <g
            key={i}
            transform={`translate(${15 + i * 13} ${340 + ((i * 7) % 13)})`}
          >
            <rect width="15" height="25" fill={i % 2 ? paper : gold} />
            <path d="M-2 0L6-7L17 0Z" fill="#ce5538" />
            <path d="M4 5V11M10 5V11" stroke={ink} strokeWidth="3" />
          </g>
        ))}
        <path fill={url("sea")} d="M0 364H640V616H0Z" />
        <path fill={url("glints")} d="M0 364H640V574H0Z" />
        <path
          stroke={gold}
          strokeWidth="3"
          d="M171 370H248M189 378H233M181 386H218M220 398H241M183 417H224M204 430H241M190 450H231M200 472H247"
        />
        <path fill={ink} d="M234 383L269 349L453 324L680 382V490Z" />
        <Hotel night={night} />
        {[285, 315, 553, 579].map((x, i) => (
          <path
            key={x}
            fill={i % 2 ? leaf : ink}
            d={`M${x} 427q-16-75 0-${98 + 17 * i}q18 48 0 ${98 + 17 * i}Z`}
          />
        ))}
        <path
          fill={night ? "#664d58" : "#e79a61"}
          d="M274 420L619 410V508L266 442Z"
        />
        <path
          fill={night ? "#db8e59" : paper}
          d="M255 420L630 407V422L259 430Z"
        />
        <path
          fill={ink}
          d="M240 435L312 432L391 450L582 444L649 471V557L395 500L345 474L287 461Z"
        />
        <path
          fill={leaf}
          d="M260 438L328 439L352 451L323 448L342 458L279 447ZM371 458L479 455L521 483L418 475Z"
        />
        <g className="rv-sail">
          <path d="M135 462V366" stroke={ink} strokeWidth="2.5" />
          <path
            d="M131 374L78 449L131 439ZM141 387Q167 409 178 449H141Z"
            fill={paper}
          />
          <path d="M133 369L109 376L133 380Z" fill="#df563b" />
          <path d="M74 454L192 451L174 468H86Z" fill={ink} />
          <path d="M79 457H183" stroke="#f4814e" strokeWidth="4" />
          <path d="M23 472H180M68 480H148" stroke={foam} strokeWidth="3" />
        </g>
        <Palm x={566} y={176} scale={1.21} ink={ink} light={leaf} />
        <Palm x={367} y={296} scale={0.57} ink={ink} light={leaf} />
        <Palm x={47} y={323} scale={0.89} ink={ink} light={leaf} />
        <path
          fill={ink}
          d="M0 473Q80 500 158 569Q289 537 366 558L442 503L554 470L640 434V625H0Z"
        />
        {[
          [110, 591],
          [10, 576],
          [466, 550],
          [577, 487],
          [352, 609],
          [550, 604],
        ].map(([x, y], i) => (
          <g key={x} transform={`translate(${x} ${y}) rotate(${i * 33})`}>
            {[0, 45, 90, 135, 180, 225, 270, 315].map((a) => (
              <path
                key={a}
                transform={`rotate(${a})`}
                fill={a % 90 === 0 ? leaf : ink}
                d="M0 0Q-32-30-8-91Q8-36 0 0"
              />
            ))}
            {[0, 1, 2, 3, 4, 5, 6].map((j) => (
              <circle
                key={j}
                cx={((j * 41) % 53) - 26}
                cy={((j * 29) % 44) - 22}
                r={(j % 3) + 4}
                fill={j % 3 ? "#eb6244" : gold}
              />
            ))}
          </g>
        ))}
        <path
          fill="none"
          stroke={night ? paper : ink}
          strokeWidth="3"
          strokeLinecap="round"
          d="M259 146q14-3 21 7q4-11 17-17M297 174q9-2 14 5q3-8 12-10M141 264q8-1 14 5q2-9 11-10"
        />
      </g>
      <g
        className="rv-postmark"
        transform="translate(532 92) rotate(14)"
        fill="none"
        stroke="currentColor"
      >
        <circle r="65" fill="var(--h-bg)" strokeWidth="2" />
        <circle r="59" strokeDasharray="1 3" strokeWidth="3" />
        <path
          id={`${id}-seal`}
          d="M-42 0a42 42 0 1 1 84 0a42 42 0 1 1-84 0"
          stroke="none"
        />
        <text
          fill="currentColor"
          stroke="none"
          fontSize="12"
          fontWeight="600"
          letterSpacing="3.1"
        >
          <textPath href={`#${id}-seal`} startOffset="25%" textAnchor="middle">
            MAILSORTER
          </textPath>
          <textPath href={`#${id}-seal`} startOffset="75%" textAnchor="middle">
            RIVIERA
          </textPath>
        </text>
        <path
          d="M-25-16H25V16H-25ZM-25-16L0 3L25-16M-25 16L-6-2M25 16L6-2"
          strokeWidth="2.5"
          strokeLinejoin="round"
        />
        <path d="M39 0h12M-39 0h-12" strokeWidth="2" />
      </g>
    </svg>
  );
}
