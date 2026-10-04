// Trip complete: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function TripComplete() {
  return (
    <View accessibilityLabel="Trip complete">
      <Text>Trip complete</Text>
      <Text>You have arrived.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
