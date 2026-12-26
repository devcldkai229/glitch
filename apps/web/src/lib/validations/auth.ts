import { z } from "zod";

// Messages are i18n keys (src/i18n), translated where they are shown.

/** The GLITCH password policy (Identity register.ValidatePassword). */
const newPassword = z
  .string()
  .min(12, "auth.validation.passwordLength")
  .regex(/[a-z]/, "auth.validation.passwordLower")
  .regex(/[A-Z]/, "auth.validation.passwordUpper")
  .regex(/[0-9]/, "auth.validation.passwordNumber");

export const registerFormSchema = z
  .object({
    email: z.email("auth.validation.email"),
    password: newPassword,
    confirmPassword: z.string().min(1, "auth.validation.confirmRequired"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "auth.validation.mismatch",
    path: ["confirmPassword"],
  });

export type RegisterFormValues = z.infer<typeof registerFormSchema>;

/** Sign-in validation only — do not reuse register password complexity. */
export const loginFormSchema = z.object({
  // Empty fields fail silently (labels are enough); only bad format gets copy.
  email: z.string().superRefine((value, ctx) => {
    const trimmed = value.trim();
    if (!trimmed) {
      ctx.addIssue({ code: "custom", message: "" });
      return;
    }
    if (!z.email().safeParse(trimmed).success) {
      ctx.addIssue({
        code: "custom",
        message: "auth.validation.email",
      });
    }
  }),
  password: z.string().superRefine((value, ctx) => {
    if (!value) {
      ctx.addIssue({ code: "custom", message: "" });
    }
  }),
});

export type LoginFormValues = z.infer<typeof loginFormSchema>;

export const otpSchema = z.object({
  code: z.string().regex(/^\d{6}$/, "auth.validation.code"),
});

export type OtpFormValues = z.infer<typeof otpSchema>;

export const forgotPasswordFormSchema = z
  .object({
    email: z.email("auth.validation.email"),
    code: z.string().regex(/^\d{6}$/, "auth.validation.code"),
    password: newPassword,
    confirmPassword: z.string().min(1, "auth.validation.confirmRequired"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "auth.validation.mismatch",
    path: ["confirmPassword"],
  });

export type ForgotPasswordFormValues = z.infer<typeof forgotPasswordFormSchema>;
