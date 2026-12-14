import { StatusBar } from 'expo-status-bar';
import { FlatList, SafeAreaView, StyleSheet, Text } from 'react-native';
import createClient from 'openapi-fetch';
import type { paths } from './src/api/schema';

// day88 ステップ1: 起動時に、v2.yaml から生成した型のクライアントを作るだけ
const client = createClient<paths>({ baseUrl: 'http://localhost:8101/v2' });

export default function App() {
  void client;
  return (
    <SafeAreaView style={styles.container}>
      <Text style={styles.title}>SNS（React Native）</Text>
      <FlatList data={[{ key: 'タイムライン' }]} renderItem={({ item }) => <Text style={styles.row}>{item.key}</Text>} />
      <StatusBar style="auto" />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff' },
  title: { fontSize: 28, fontWeight: 'bold', padding: 16 },
  row: { fontSize: 17, padding: 16 },
});
