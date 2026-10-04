// Trip summary: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Summary() {
  return (
    <View accessibilityLabel="Trip summary">
      <Text>Trip summary</Text>
      <Text>The trip is complete.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
