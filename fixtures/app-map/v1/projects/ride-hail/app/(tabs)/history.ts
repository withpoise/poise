// Trip history: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function History() {
  return (
    <View accessibilityLabel="Trip history">
      <Text>Trip history</Text>
      <Text>Your past trips, newest first.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
