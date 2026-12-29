import { type Mark, pageSize } from "../../../shared/services/files/pdf";

/** A page of the PDF, drawn from the same marks as the file. */
export function PageView({ marks, label }: { marks: Mark[]; label: string }) {
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${pageSize.width} ${pageSize.height}`}
      className="mx-auto block w-full max-w-160 bg-surface shadow-sm"
    >
      {marks.map((mark) =>
        mark.kind === "box" ? (
          <rect
            key={`box ${mark.x} ${mark.y}`}
            x={mark.x}
            y={mark.y}
            width={mark.width}
            height={mark.height}
            fill={mark.color}
          />
        ) : (
          <text
            key={`text ${mark.x} ${mark.y}`}
            x={mark.x}
            y={mark.y}
            fontSize={mark.size}
            fontWeight={mark.isBold ? 700 : 400}
            fontFamily="Helvetica, Arial, sans-serif"
            fill={mark.color}
          >
            {mark.text}
          </text>
        ),
      )}
    </svg>
  );
}
