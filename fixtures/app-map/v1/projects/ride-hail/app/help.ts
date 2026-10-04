// Help: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Help() {
  return (
    <View accessibilityLabel="Help">
      <Text>Help</Text>
      <Text>Search the help topics.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
