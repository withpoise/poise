// Trip in progress: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function InTrip() {
  return (
    <View accessibilityLabel="Trip in progress">
      <Text>Trip in progress</Text>
      <Text>Drive to the destination.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
