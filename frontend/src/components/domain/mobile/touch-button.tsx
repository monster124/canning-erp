"use client";

import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cn } from "@/lib/utils/cn";

interface TouchButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  asChild?: boolean;
  variant?: "primary" | "secondary" | "danger";
}

const VARIANTS = {
  primary: "bg-primary text-primary-foreground active:bg-primary/80",
  secondary: "bg-secondary text-secondary-foreground active:bg-secondary/80",
  danger: "bg-destructive text-destructive-foreground active:bg-destructive/80",
};

export const TouchButton = React.forwardRef<HTMLButtonElement, TouchButtonProps>(
  ({ className, variant = "primary", asChild, ...props }, ref) => {
    const Comp = asChild ? Slot : "button";
    return (
      <Comp
        ref={ref}
        // Touch-цель 56px, крупный текст, tactile feedback через active:
        // отсутствует hover-состояние (палец), active:bg имитирует нажатие
        className={cn(
          "flex min-h-touch items-center justify-center rounded-lg px-6 py-4 text-base font-semibold",
          "transition-transform select-none touch-manipulation active:scale-[0.98]",
          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
          "disabled:pointer-events-none disabled:opacity-50",
          VARIANTS[variant],
          className
        )}
        {...props}
      />
    );
  }
);
TouchButton.displayName = "TouchButton";