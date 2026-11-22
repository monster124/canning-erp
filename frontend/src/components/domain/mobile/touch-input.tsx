"use client";

import * as React from "react";
import { cn } from "@/lib/utils/cn";

interface TouchInputProps extends React.InputHTMLAttributes<HTMLInputElement> {}

export const TouchInput = React.forwardRef<HTMLInputElement, TouchInputProps>(
  ({ className, type, ...props }, ref) => (
    <input
      ref={ref}
      type={type}
      className={cn(
        // 16px+ шрифт — iOS не зумит при фокусе
        "flex h-14 min-w-touch w-full rounded-lg border border-input bg-background px-4 text-base",
        "placeholder:text-muted-foreground",
        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
        "disabled:cursor-not-allowed disabled:opacity-50",
        className
      )}
      {...props}
    />
  )
);
TouchInput.displayName = "TouchInput";