import { z } from "zod";

export const registerFormSchema = z
  .object({
    email: z.email("Enter a valid email address"),
    password: z
      .string()
      .min(12, "Password must be at least 12 characters")
      .regex(/[a-z]/, "Include a lowercase letter")
      .regex(/[A-Z]/, "Include an uppercase letter")
      .regex(/[0-9]/, "Include a number"),
    confirmPassword: z.string().min(1, "Confirm your password"),
  })
  .refine((data) => data.password === data.confirmPassword, {
    message: "Passwords do not match",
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
        message: "Enter a valid email address",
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
  code: z.string().regex(/^\d{6}$/, "Enter the 6-digit code"),
});

export type OtpFormValues = z.infer<typeof otpSchema>;

export const forgotPasswordFormSchema = z.object({
  email: z.email("Enter a valid email address"),
  code: z.string().regex(/^\d{6}$/, "Enter the 6-digit code"),
});

export type ForgotPasswordFormValues = z.infer<typeof forgotPasswordFormSchema>;
