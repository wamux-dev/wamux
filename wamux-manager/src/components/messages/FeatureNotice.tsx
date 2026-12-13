import { Info } from 'lucide-react';

export default function FeatureNotice({
  summary,
  howLabel,
  how,
}: {
  summary: string;
  howLabel: string;
  how: string;
}) {
  return (
    <div className="flex items-start gap-2 border-b border-border bg-muted/50 px-4 py-2 text-xs text-muted-foreground">
      <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
      <div className="min-w-0">
        <p>{summary}</p>
        <details className="mt-1">
          <summary className="cursor-pointer text-foreground/80">{howLabel}</summary>
          <p className="mt-1">{how}</p>
        </details>
      </div>
    </div>
  );
}

