const cronRanges = [
  [0, 59],
  [0, 23],
  [1, 31],
  [1, 12],
  [0, 6],
];

function parseCronInteger(value: string): number {
  return value.trim() === value && /^\+?\d+$/.test(value) ? Number(value) : NaN;
}

export function validateCronExpression(expression: string): boolean {
  const fields = expression.split(" ");
  return (
    expression.length <= 1024 &&
    fields.length === cronRanges.length &&
    fields.every((field, index) => {
      const [min, max] = cronRanges[index];
      return field.split(",").every((segment) => {
        const [range, stepText = "1", ...extraSteps] = segment.split("/");
        const step = parseCronInteger(stepText);
        if (extraSteps.length || !(step >= 1 && step <= max)) return false;
        if (range === "*") return true;

        const [startText, endText, ...extraBounds] = range.split("-");
        const start = parseCronInteger(startText);
        const end = endText === undefined ? start : parseCronInteger(endText);
        return !extraBounds.length && (endText !== undefined || step === 1) && start >= min && end >= start && end <= max;
      });
    })
  );
}

export const formatCronExecution = (timestamp: string) => `${timestamp.slice(0, 19).replace("T", " ")} ${timestamp.slice(19).replace(/^Z$/, "+00:00")}`;
