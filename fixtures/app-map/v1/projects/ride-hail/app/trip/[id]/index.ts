// Driver arriving: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function DriverArriving() {
  return (
    <View accessibilityLabel="Driver arriving">
      <Text>Driver arriving</Text>
      <Text>Follow the driver to the pickup point.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
