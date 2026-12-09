const mousePosition = {
  x: 0,
  y: 0,
  distLeft: 0,
  distTop: 0,
  distRight: 0,
  distBottom: 0,
};
window.addEventListener('mousemove', (e) => {
  const x = e.clientX;
  const y = e.clientY;
  mousePosition.x = x;
  mousePosition.y = y;
  // 到视口四边的距离
  const distLeft = x;
  const distTop = y;
  const distRight = window.innerWidth - x;
  const distBottom = window.innerHeight - y;
  mousePosition.distLeft = distLeft;
  mousePosition.distTop = distTop;
  mousePosition.distRight = distRight;
  mousePosition.distBottom = distBottom;
});

export default ()=>mousePosition;

