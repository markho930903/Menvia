import { useId } from "react";

// A shared edge-to-edge illustration for the menu preview and material swatches.
export function Landscape() {
  const id = useId();
  const paint = (name: string) => `url(#${id}-${name})`;
  return (
    <svg
      className="landscape"
      viewBox="0 0 560 210"
      preserveAspectRatio="xMidYMid slice"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={id + "-sky"} x1="0" x2=".25" y1="0" y2="1">
          <stop stopColor="#81b9fa" />
          <stop offset=".52" stopColor="#c7ddff" />
          <stop offset="1" stopColor="#ffdec8" />
        </linearGradient>
        <radialGradient id={id + "-glow"}>
          <stop stopColor="#fff9de" />
          <stop offset="1" stopColor="#ffefce" stopOpacity="0" />
        </radialGradient>
        <linearGradient id={id + "-far"} x2=".35" y2="1">
          <stop stopColor="#f6e5ee" />
          <stop offset="1" stopColor="#86a6e8" />
        </linearGradient>
        <linearGradient id={id + "-mid"} x1=".8" x2=".35" y2="1">
          <stop stopColor="#9fc4ff" />
          <stop offset=".46" stopColor="#6d9aef" />
          <stop offset="1" stopColor="#395ed3" />
        </linearGradient>
        <linearGradient id={id + "-near"} x1="0" x2="1" y2=".6">
          <stop stopColor="#86bcfa" />
          <stop offset=".5" stopColor="#386fe3" />
          <stop offset="1" stopColor="#2544a7" />
        </linearGradient>
        <linearGradient id={id + "-ridge"} x1="0" x2=".95" y1=".2" y2=".9">
          <stop stopColor="#98d9ff" />
          <stop offset=".45" stopColor="#439de6" />
          <stop offset="1" stopColor="#2147b5" />
        </linearGradient>
      </defs>
      <path fill={paint("sky")} d="M0 0H560V210H0Z" />
      <ellipse fill={paint("glow")} cx="176" cy="109" rx="197" ry="110" />
      <circle cx="176" cy="91" r="25" fill="#fffbeb" opacity=".93" />
      <path
        fill={paint("far")}
        d="M0 122Q73 114 133 129T259 137C307 126 344 79 387 97S477 141 560 72V210H0Z"
      />
      <path
        fill={paint("mid")}
        d="M0 158C81 183 152 98 222 119S301 151 364 130C452 101 472 42 560 52V210H0Z"
      />
      <path
        fill={paint("near")}
        d="M0 136C95 105 160 122 238 154C330 192 409 146 458 119S535 80 560 85V210H0Z"
      />
      <path
        fill={paint("ridge")}
        d="M0 172C127 123 205 161 297 187C380 210 494 115 560 131V210H0Z"
      />
      <path
        fill="#183999"
        opacity=".62"
        d="M253 210C382 186 474 191 560 148V210Z"
      />
    </svg>
  );
}
