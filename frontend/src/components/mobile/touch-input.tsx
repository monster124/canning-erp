"use client";

import { forwardRef } from "react";
import { cn } from "@/lib/utils/cn";

interface TouchInputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  error?: string;
}

export const TouchInput = forwardRef<HTMLInputElement, TouchInputProps>(
  ({ className, label, error, ...props }, ref) => {
    return (
      <div className="space-y-1">
        {label && (
          <label className="block text-sm font-medium text-foreground">
            {label}
          </label>
        )}
        <input
          ref={ref}
          className={cn(
            "min-h-touch w-full rounded-lg border bg-background px-4 text-base",
            "focus:outline-none focus:ring-2 focus:ring-primary",
            error && "border-destructive",
            className,
          )}
          {...props}
        />
        {error && (
          <p className="text-sm text-destructive">{error}</p>
        )}
      </div>
    );
  },
);
TouchInput.displayName = "TouchInput";