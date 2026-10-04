// Trip detail: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function TripDetail() {
  return (
    <View accessibilityLabel="Trip detail">
      <Text>Trip detail</Text>
      <Text>The route and the driver of this trip.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
