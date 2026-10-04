// Share live trip: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function ShareTrip() {
  return (
    <View accessibilityLabel="Share live trip">
      <Text>Share live trip</Text>
      <Text>Let a contact follow this trip.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
