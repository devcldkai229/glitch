/** A vertical radio group with a hint under each option. */
import { Pressable, StyleSheet, Text, View } from "react-native";
import { colors, fonts, radius, space } from "@/theme";

export function Choice<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: string; hint?: string }[];
}) {
  return (
    <View style={styles.group} accessibilityRole="radiogroup">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <Pressable
            key={o.value}
            onPress={() => onChange(o.value)}
            style={[styles.option, on && styles.optionOn]}
            accessibilityRole="radio"
            accessibilityState={{ checked: on }}
          >
            <View style={[styles.radio, on && styles.radioOn]} />
            <View style={styles.flex}>
              <Text style={styles.optionLabel}>{o.label}</Text>
              {o.hint ? <Text style={styles.optionHint}>{o.hint}</Text> : null}
            </View>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  group: { gap: space.sm },
  option: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.md,
    padding: space.md,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
  },
  optionOn: { borderColor: colors.accent },
  radio: { width: 18, height: 18, borderRadius: 9, borderWidth: 2, borderColor: colors.muted },
  radioOn: { borderColor: colors.accent, backgroundColor: colors.accent },
  optionLabel: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15 },
  optionHint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 2 },
});
