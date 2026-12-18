/**
 * Sign-in: email + password through POST /api/mobile/session, or Google
 * through the PKCE + confirm-page flow (contracts/mobile-session.md).
 * Registration and password reset stay on the web for now.
 */
import { Ionicons } from "@expo/vector-icons";
import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { useState } from "react";
import { ActivityIndicator, Linking, StyleSheet, Text, TextInput, View } from "react-native";
import { KeyboardAwareScrollView } from "react-native-keyboard-controller";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Body, Button, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError, BFF_URL, signInWith } from "@/lib/api";
import { APP_SCHEME } from "@/lib/config";
import { base64Url, parseAuthReturn, verifierFrom } from "@/lib/pkce";
import { colors, fonts, radius, space } from "@/theme";

function errorText(code: string): string {
  const known = ["invalid_input", "invalid_credentials", "unconfirmed", "rate_limited", "unavailable", "network_error", "oauth_failed", "cancelled"];
  return t(`login.errors.${known.includes(code) ? code : "unavailable"}`);
}

export default function Login() {
  const insets = useSafeAreaInsets();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState<"password" | "google" | null>(null);
  const [error, setError] = useState<string | null>(null);

  const signIn = async () => {
    if (!email.trim() || !password) {
      setError(errorText("invalid_input"));
      return;
    }
    setBusy("password");
    setError(null);
    try {
      await signInWith("/api/mobile/session", { email: email.trim(), password });
    } catch (err) {
      setError(errorText(err instanceof ApiError ? err.code : "unavailable"));
    } finally {
      setBusy(null);
    }
  };

  const google = async () => {
    setBusy("google");
    setError(null);
    try {
      const verifier = verifierFrom(Crypto.getRandomBytes(32));
      const digest = await Crypto.digest(Crypto.CryptoDigestAlgorithm.SHA256, new TextEncoder().encode(verifier));
      const challenge = base64Url(new Uint8Array(digest));
      const res = await WebBrowser.openAuthSessionAsync(
        `${BFF_URL}/api/mobile/oauth/google/start?challenge=${challenge}`,
        `${APP_SCHEME}://auth`,
      );
      if (res.type !== "success") {
        setError(errorText("cancelled"));
        return;
      }
      const out = parseAuthReturn(res.url);
      if ("error" in out) {
        setError(errorText(out.error));
        return;
      }
      await signInWith("/api/mobile/session/exchange", { code: out.code, verifier });
    } catch (err) {
      setError(errorText(err instanceof ApiError ? err.code : "oauth_failed"));
    } finally {
      setBusy(null);
    }
  };

  return (
    <KeyboardAwareScrollView
      style={styles.flex}
      contentContainerStyle={[styles.container, { paddingTop: insets.top + space.xl * 2, paddingBottom: insets.bottom + space.xl }]}
      keyboardShouldPersistTaps="handled"
    >
      <Text style={styles.brand}>GLITCH</Text>
      <Title>{t("login.title")}</Title>
      <Muted>{t("login.subtitle")}</Muted>

      <View style={styles.form}>
        <Text style={styles.label}>{t("login.email")}</Text>
        <TextInput
          value={email}
          onChangeText={setEmail}
          autoCapitalize="none"
          autoComplete="email"
          keyboardType="email-address"
          textContentType="emailAddress"
          style={styles.input}
          placeholderTextColor={colors.muted}
          accessibilityLabel={t("login.email")}
          returnKeyType="next"
        />
        <Text style={styles.label}>{t("login.password")}</Text>
        <TextInput
          value={password}
          onChangeText={setPassword}
          secureTextEntry
          autoComplete="password"
          textContentType="password"
          style={styles.input}
          accessibilityLabel={t("login.password")}
          returnKeyType="go"
          onSubmitEditing={signIn}
        />
        {error ? (
          <Text style={styles.error} accessibilityLiveRegion="assertive">
            {error}
          </Text>
        ) : null}
        <Button
          label={t("login.submit")}
          onPress={signIn}
          disabled={busy !== null}
          icon={busy === "password" ? <ActivityIndicator color={colors.bg} /> : undefined}
        />
        <Body style={styles.or}>{t("login.or")}</Body>
        <Button
          label={t("login.google")}
          variant="secondary"
          onPress={google}
          disabled={busy !== null}
          icon={busy === "google" ? <ActivityIndicator color={colors.text} /> : <Ionicons name="logo-google" size={18} color={colors.text} />}
        />
      </View>

      <Text style={styles.link} onPress={() => void Linking.openURL(`${BFF_URL}/forgot-password`)} accessibilityRole="link">
        {t("login.forgot")}
      </Text>
      <Text style={styles.link} onPress={() => void Linking.openURL(`${BFF_URL}/register`)} accessibilityRole="link">
        {t("login.register")}
      </Text>
    </KeyboardAwareScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  container: { paddingHorizontal: space.xl, gap: space.sm },
  brand: { color: colors.accent, fontFamily: fonts.display, fontSize: 32, marginBottom: space.lg, letterSpacing: 2 },
  form: { marginTop: space.xl, gap: space.sm },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.sm },
  input: {
    minHeight: 48,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 16,
    paddingHorizontal: space.md,
  },
  error: { color: colors.danger, fontFamily: fonts.bodyMedium, fontSize: 14, marginVertical: space.sm },
  or: { textAlign: "center", color: colors.muted, marginVertical: space.sm },
  link: { color: colors.accent, fontFamily: fonts.bodyMedium, fontSize: 14, textAlign: "center", marginTop: space.lg },
});
