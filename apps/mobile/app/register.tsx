/**
 * Create an account: email + password (Identity register), then the
 * six-digit code from the email (verify-email with the ticket register
 * returned), then sign in. New accounts go on to onboarding.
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

export default function Register() {
  const [step, setStep] = useState<"form" | "verify">("form");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [code, setCode] = useState("");
  const [ticket, setTicket] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fail = (err: unknown) => setError(t(accountErrorKey(err instanceof ApiError ? err.code : undefined)));

  const signIn = async () => {
    try {
      await signInWith("/api/mobile/session", { email: email.trim(), password });
    } catch {
      // The account exists; signing in by hand still works.
      Alert.alert(t("account.created"));
      router.replace("/login");
    }
  };

  const submit = async () => {
    setError(null);
    if (!emailOk(email)) return setError(t("account.errors.email"));
    const pw = passwordProblem(password);
    if (pw) return setError(t(pw));
    if (password !== confirm) return setError(t("account.errors.mismatch"));
    setBusy(true);
    try {
      const r = await account.register(email.trim(), password);
      if (r.user_confirmed) await signIn();
      else {
        setTicket(r.verification_ticket ?? null);
        setStep("verify");
      }
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const verify = async () => {
    setError(null);
    const c = cleanCode(code);
    if (c.length < 4) return setError(t("account.errors.invalid_code"));
    setBusy(true);
    try {
      await account.verifyEmail(email.trim(), c, ticket);
      await signIn();
    } catch (err) {
      if (err instanceof ApiError && err.code === "already_confirmed") await signIn();
      else fail(err);
    } finally {
      setBusy(false);
    }
  };

  const resend = async () => {
    try {
      await account.resendVerification(email.trim());
      Alert.alert(t("account.codeSent"));
    } catch (err) {
      fail(err);
    }
  };

  return (
    <FormScreen top={false}>
      <Stack.Screen options={{ title: t("account.registerTitle"), headerShown: true }} />
      {step === "form" ? (
        <>
          <Title>{t("account.registerTitle")}</Title>
          <Muted>{t("account.registerSubtitle")}</Muted>
          <Field
            label={t("login.email")}
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            autoComplete="email"
            keyboardType="email-address"
            textContentType="emailAddress"
          />
          <Field
            label={t("login.password")}
            value={password}
            onChangeText={setPassword}
            secureTextEntry
            autoComplete="new-password"
            textContentType="newPassword"
            hint={t("account.passwordHint")}
          />
          <Field label={t("account.confirmPassword")} value={confirm} onChangeText={setConfirm} secureTextEntry autoComplete="new-password" />
          <FormError text={error} />
          <Button
            label={t("account.create")}
            onPress={() => void submit()}
            disabled={busy}
            icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
          />
          <FormLink label={t("account.haveAccount")} onPress={() => router.back()} />
        </>
      ) : (
        <>
          <Title>{t("account.verifyTitle")}</Title>
          <Muted>{t("account.verifySubtitle", { email: email.trim() })}</Muted>
          <Field
            label={t("account.code")}
            value={code}
            onChangeText={setCode}
            keyboardType="number-pad"
            autoComplete="one-time-code"
            textContentType="oneTimeCode"
            maxLength={12}
          />
          <FormError text={error} />
          <Button
            label={t("account.verify")}
            onPress={() => void verify()}
            disabled={busy}
            icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
          />
          <FormLink label={t("account.resend")} onPress={() => void resend()} />
        </>
      )}
    </FormScreen>
  );
}
