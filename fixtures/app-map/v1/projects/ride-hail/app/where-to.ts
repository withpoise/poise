// Where to: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function WhereTo() {
  return (
    <View accessibilityLabel="Where to">
      <Text>Where to</Text>
      <Text>Search for a destination or choose a saved place.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
