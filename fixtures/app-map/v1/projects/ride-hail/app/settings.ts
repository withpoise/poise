// Settings: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Settings() {
  return (
    <View accessibilityLabel="Settings">
      <Text>Settings</Text>
      <Text>Language and notifications.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
