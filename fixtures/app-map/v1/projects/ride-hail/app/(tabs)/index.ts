// Where to?: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Home() {
  return (
    <View accessibilityLabel="Where to?">
      <Text>Where to?</Text>
      <Text>Pick a destination or open a recent place.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
