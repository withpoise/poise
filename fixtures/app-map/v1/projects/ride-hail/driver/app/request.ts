// Trip request: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function TripRequest() {
  return (
    <View accessibilityLabel="Trip request">
      <Text>Trip request</Text>
      <Text>Accept or decline the request.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
