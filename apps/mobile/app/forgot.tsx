/**
 * Password reset: the email gets a code (Identity forgot-password, always
 * answers the same so it never tells whether an account exists), then the
 * code and a new password. Every device is signed out; this one signs in.
 */
import { router, Stack } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Alert } from "react-native";
import { Field, FormError, FormLink, FormScreen } from "@/components/form";
import { Button, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { account, accountErrorKey } from "@/lib/account";
import { ApiError, signInWith } from "@/lib/api";
import { cleanCode, emailOk, passwordProblem } from "@/lib/validate";
import { colors } from "@/theme";

export default function Forgot() {
  const [step, setStep] = useState<"email" | "reset">("email");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fail = (err: unknown) => setError(t(accountErrorKey(err instanceof ApiError ? err.code : undefined)));

  const send = async () => {
    setError(null);
    if (!emailOk(email)) return setError(t("account.errors.email"));
    setBusy(true);
    try {
      await account.forgotPassword(email.trim());
      setStep("reset");
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const reset = async () => {
    setError(null);
    const c = cleanCode(code);
    if (c.length < 4) return setError(t("account.errors.invalid_code"));
    const pw = passwordProblem(password);
    if (pw) return setError(t(pw));
    setBusy(true);
    try {
      await account.confirmReset(email.trim(), c, password);
      try {
        await signInWith("/api/mobile/session", { email: email.trim(), password });
      } catch {
        Alert.alert(t("account.resetDone"));
        router.replace("/login");
      }
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  return (
    <FormScreen top={false}>
      <Stack.Screen options={{ title: t("account.forgotTitle"), headerShown: true }} />
      <Title>{t("account.forgotTitle")}</Title>
      {step === "email" ? (
        <>
          <Muted>{t("account.forgotSubtitle")}</Muted>
          <Field
            label={t("login.email")}
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            autoComplete="email"
            keyboardType="email-address"
          />
          <FormError text={error} />
          <Button
            label={t("account.sendCode")}
            onPress={() => void send()}
            disabled={busy}
            icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
          />
        </>
      ) : (
        <>
          <Muted>{t("account.resetSubtitle", { email: email.trim() })}</Muted>
          <Field
            label={t("account.code")}
            value={code}
            onChangeText={setCode}
            keyboardType="number-pad"
            autoComplete="one-time-code"
            maxLength={12}
          />
          <Field
            label={t("account.newPassword")}
            value={password}
            onChangeText={setPassword}
            secureTextEntry
            autoComplete="new-password"
            hint={t("account.passwordHint")}
          />
          <FormError text={error} />
          <Button
            label={t("account.resetSubmit")}
            onPress={() => void reset()}
            disabled={busy}
            icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
          />
          <FormLink label={t("account.resend")} onPress={() => void send()} />
        </>
      )}
      <FormLink label={t("account.backToLogin")} onPress={() => router.back()} />
    </FormScreen>
  );
}
