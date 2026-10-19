import { z } from "zod";

export const exampleFormSchema = z.object({
  email: z.email(),
  password: z.string().min(8),
});

export type ExampleFormValues = z.infer<typeof exampleFormSchema>;
