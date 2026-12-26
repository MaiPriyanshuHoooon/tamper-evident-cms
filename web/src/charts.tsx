// Bars for figures (F5.17), drawn here as SVG. The name and the number of each bar are written as text, so the
// chart is read without its colour, by a screen reader, and on paper. The bar itself is a picture only.
export interface Bar {
  name: string;
  value: number;
  /** The number as the table words it. */
  text: string;
}

export function BarChart({ title, bars }: { title: string; bars: Bar[] }) {
  const max = Math.max(1, ...bars.map((b) => b.value));
  return (
    <figure className="chart">
      <figcaption>{title}</figcaption>
      <ul>
        {bars.map((b) => (
          <li key={b.name}>
            <span>{b.name}</span>
            <span className="mono">{b.text}</span>
            <svg width="100%" height="10" aria-hidden="true">
              <rect className="chart-track" width="100%" height="10" rx="2" />
              {b.value > 0 && <rect className="chart-bar" width={`${Math.max(1, Math.round((b.value / max) * 100))}%`} height="10" rx="2" />}
            </svg>
          </li>
        ))}
      </ul>
    </figure>
  );
}
