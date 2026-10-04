// Account: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Account() {
  return (
    <View accessibilityLabel="Account">
      <Text>Account</Text>
      <Text>Settings, safety, help, and driving.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
