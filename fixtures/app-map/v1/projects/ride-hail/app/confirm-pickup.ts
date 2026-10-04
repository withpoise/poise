// Confirm pickup: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function ConfirmPickup() {
  return (
    <View accessibilityLabel="Confirm pickup">
      <Text>Confirm pickup</Text>
      <Text>Move the pin to the pickup point.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
