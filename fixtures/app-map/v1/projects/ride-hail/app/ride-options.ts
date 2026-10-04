// Ride options: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function RideOptions() {
  return (
    <View accessibilityLabel="Ride options">
      <Text>Ride options</Text>
      <Text>Compare the rides that can pick you up.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
