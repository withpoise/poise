// Upload documents: an invented screen of the ride-hail fixture.
import { View, Text, Pressable } from "react-native";

export default function Documents() {
  return (
    <View accessibilityLabel="Upload documents">
      <Text>Upload documents</Text>
      <Text>Add the documents we need.</Text>
      <Pressable accessibilityRole="button">
        <Text>Continue</Text>
      </Pressable>
    </View>
  );
}
