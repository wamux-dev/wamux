import * as React from "react";
import { cn } from "@/utils/cn";

export interface SwitchProps
  extends Omit<React.InputHTMLAttributes<HTMLInputElement>, "type"> {}

/**
 * Accessible toggle switch backed by a real checkbox input, so it works with
 * react-hook-form `register()`, labels, keyboard and screen readers alike.
 */
const Switch = React.forwardRef<HTMLInputElement, SwitchProps>(
  ({ className, disabled, ...props }, ref) => (
    <span
      className={cn(
        "relative inline-flex shrink-0 items-center",
        disabled && "cursor-not-allowed opacity-50",
        className
      )}
    >
      <input
        ref={ref}
        type="checkbox"
        role="switch"
        className="peer absolute inset-0 z-10 m-0 h-full w-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
        disabled={disabled}
        {...props}
      />
      <span
        aria-hidden="true"
        className="pointer-events-none relative h-5 w-9 rounded-full bg-muted transition-colors duration-200 peer-checked:bg-primary peer-focus-visible:ring-2 peer-focus-visible:ring-ring peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-background after:absolute after:left-0.5 after:top-0.5 after:h-4 after:w-4 after:rounded-full after:bg-background after:shadow-sm after:transition-transform after:duration-200 peer-checked:after:translate-x-4"
      />
    </span>
  )
);
Switch.displayName = "Switch";

export { Switch };
