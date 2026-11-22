import { z } from "zod";

export const loginSchema = z.object({
  email: z
    .string()
    .min(1, "Email обязателен")
    .email("Некорректный email"),
  password: z
    .string()
    .min(1, "Пароль обязателен")
    .max(128, "Пароль слишком длинный"),
});

export type LoginInput = z.infer<typeof loginSchema>;

export const changePasswordSchema = z
  .object({
    currentPassword: z.string().min(1, "Текущий пароль обязателен"),
    newPassword: z
      .string()
      .min(10, "Минимум 10 символов")
      .regex(/[A-ZА-Я]/, "Нужна заглавная буква")
      .regex(/[a-zа-я]/, "Нужна строчная буква")
      .regex(/[0-9]/, "Нужна цифра")
      .max(128, "Пароль слишком длинный"),
    confirmPassword: z.string().min(1, "Подтвердите пароль"),
  })
  .refine((data) => data.newPassword === data.confirmPassword, {
    message: "Пароли не совпадают",
    path: ["confirmPassword"],
  })
  .refine((data) => data.newPassword !== data.currentPassword, {
    message: "Новый пароль не должен совпадать с текущим",
    path: ["newPassword"],
  });

export type ChangePasswordInput = z.infer<typeof changePasswordSchema>;