// Verification status: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Verification() {
  return (
    <View accessibilityLabel="Verification status">
      <Text>Verification status</Text>
      <Text>We are checking your documents.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
