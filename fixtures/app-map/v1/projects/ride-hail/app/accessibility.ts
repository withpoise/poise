// Accessibility needs: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function AccessibilityNeeds() {
  return (
    <View accessibilityLabel="Accessibility needs">
      <Text>Accessibility needs</Text>
      <Text>Tell us what would make the ride easier.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
