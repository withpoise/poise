// Navigate to pickup: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Navigate() {
  return (
    <View accessibilityLabel="Navigate to pickup">
      <Text>Navigate to pickup</Text>
      <Text>Follow the route to the pickup point.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
