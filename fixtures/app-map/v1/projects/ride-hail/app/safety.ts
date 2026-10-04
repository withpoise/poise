// Safety center: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Safety() {
  return (
    <View accessibilityLabel="Safety center">
      <Text>Safety center</Text>
      <Text>Tools to feel secure on every trip.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
