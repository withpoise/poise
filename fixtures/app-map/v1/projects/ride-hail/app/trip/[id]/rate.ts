// Rate your driver: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function RateDriver() {
  return (
    <View accessibilityLabel="Rate your driver">
      <Text>Rate your driver</Text>
      <Text>Tell us how the ride went.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
