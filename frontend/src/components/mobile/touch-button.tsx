"use client";

import { forwardRef } from "react";
import { cn } from "@/lib/utils/cn";

interface TouchButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "destructive" | "success" | "outline";
  size?: "sm" | "md" | "lg" | "xl";
  haptic?: boolean;
}

const variantStyles = {
  primary: "bg-primary text-primary-foreground hover:bg-primary/90",
  secondary: "bg-secondary text-secondary-foreground hover:bg-secondary/80",
  destructive: "bg-destructive text-destructive-foreground hover:bg-destructive/90",
  success: "bg-green-600 text-white hover:bg-green-700",
  outline: "border border-input bg-background hover:bg-accent",
};

const sizeStyles = {
  sm: "min-h-touch min-w-touch px-3 text-sm",
  md: "min-h-touch min-w-touch px-4 text-base",
  lg: "min-h-[56px] min-w-[56px] px-6 text-lg",
  xl: "min-h-[64px] min-w-[64px] px-8 text-xl",
};

export const TouchButton = forwardRef<HTMLButtonElement, TouchButtonProps>(
  ({ className, variant = "primary", size = "md", haptic = true, onClick, children, ...props }, ref) => {
    return (
      <button
        ref={ref}
        className={cn(
          "inline-flex items-center justify-center gap-2 rounded-lg font-medium transition-colors",
          "active:scale-95 select-none touch-manipulation",
          variantStyles[variant],
          sizeStyles[size],
          className,
        )}
        onClick={(e) => {
          if (haptic) vibrate(15);
          onClick?.(e);
        }}
        {...props}
      >
        {children}
      </button>
    );
  },
);
TouchButton.displayName = "TouchButton";

function vibrate(pattern: number | number[]) {
  if (typeof navigator !== "undefined" && "vibrate" in navigator) {
    navigator.vibrate(pattern);
  }
}