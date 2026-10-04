// You are offline: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Offline() {
  return (
    <View accessibilityLabel="You are offline">
      <Text>You are offline</Text>
      <Text>Go online to receive trip requests.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
